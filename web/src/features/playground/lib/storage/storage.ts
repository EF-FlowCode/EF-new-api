import { useAuthStore } from '@/stores/auth-store'
import { MESSAGE_STATUS, STORAGE_KEYS } from '../../constants'
import type {
  PlaygroundConfig,
  ParameterEnabled,
  Message,
  MessageAttachment,
  Session,
  SystemPreset,
} from '../../types'
import {
  finalizeMessage,
  isAssistantMessagePending,
  sanitizeMessagesOnLoad,
} from '../message/message-streaming-utils'
import { completeAssistantTiming } from '../message/message-timing-utils'
import { hasMessageContent } from '../message/message-utils'
import { createSessionStore, type SessionStore } from '../session/session-utils'
import {
  MAX_LOADED_MESSAGE_CHARS,
  MAX_LOADED_MESSAGES_CHARS,
  MAX_STORED_MESSAGES,
  MAX_STORED_MESSAGES_BYTES,
  MAX_STORED_SESSION_CHARS,
  MAX_STORED_SESSIONS_TOTAL_CHARS,
  SESSION_STORAGE_VERSION,
  STORAGE_VERSION,
  messagesSchema,
  parameterEnabledSchema,
  playgroundConfigSchema,
  sessionSchema,
  storedMessageSchema,
  systemPresetSchema,
} from './storage-schema'

type StoredEnvelope<T> = {
  version: number
  data: T
}

const TRUNCATED_CONTENT_SUFFIX = '\n\n[...]'
const MIN_PREFIX_COLLAPSE_LENGTH = 2000
const MIN_REPEATED_SECTION_COUNT = 3
const SECTION_HEADING_LINE_PATTERN = /^#{2,6}\s+\d+\.\s+.+$/gm

function getUserStorageKey(key: string): string | null {
  // Legacy data has no owner; never assign it to the next signed-in account.
  for (const legacyKey of Object.values(STORAGE_KEYS)) {
    localStorage.removeItem(legacyKey)
  }
  const userId = useAuthStore.getState().auth.user?.id
  return userId == null ? null : `${key}:${userId}`
}

function readStoredValue(baseKey: string): unknown | null {
  const key = getUserStorageKey(baseKey)
  if (!key) return null
  const saved = localStorage.getItem(key)
  if (!saved) return null

  return JSON.parse(saved) as unknown
}

function readStoredMessagesValue(): unknown | null {
  const key = getUserStorageKey(STORAGE_KEYS.MESSAGES)
  if (!key) return null
  const saved = localStorage.getItem(key)
  if (!saved) return null

  if (saved.length > MAX_STORED_MESSAGES_BYTES) {
    localStorage.removeItem(key)
    return null
  }

  return JSON.parse(saved) as unknown
}

function unwrapStoredValue(value: unknown): unknown {
  if (!value || typeof value !== 'object') {
    return value
  }

  if ('version' in value && 'data' in value) {
    return (value as StoredEnvelope<unknown>).data
  }

  return value
}

function writeStoredValue<T>(baseKey: string, data: T): void {
  const key = getUserStorageKey(baseKey)
  if (!key) return
  const payload: StoredEnvelope<T> = {
    version: STORAGE_VERSION,
    data,
  }

  localStorage.setItem(key, JSON.stringify(payload))
}

function trimMessages(messages: Message[]): Message[] {
  if (messages.length <= MAX_STORED_MESSAGES) {
    return messages
  }

  return messages.slice(-MAX_STORED_MESSAGES)
}

function getMessageSize(message: Message): number {
  const versionsSize = message.versions.reduce(
    (total, version) => total + version.content.length,
    0
  )
  const reasoningSize = message.reasoning?.content.length ?? 0

  return versionsSize + reasoningSize
}

function truncateText(text: string, maxLength: number): string {
  if (text.length <= maxLength) {
    return text
  }

  if (maxLength <= TRUNCATED_CONTENT_SUFFIX.length) {
    return text.slice(0, maxLength)
  }

  return `${text.slice(0, maxLength - TRUNCATED_CONTENT_SUFFIX.length)}${TRUNCATED_CONTENT_SUFFIX}`
}

type SectionOccurrence = {
  heading: string
  index: number
}

function getSectionOccurrences(text: string): SectionOccurrence[] {
  const occurrences: SectionOccurrence[] = []
  const matches = text.matchAll(SECTION_HEADING_LINE_PATTERN)
  for (const match of matches) {
    const index = match.index
    if (index === undefined) {
      continue
    }

    occurrences.push({
      heading: match[0],
      index,
    })
  }

  return occurrences
}

function getHeadingCounts(
  occurrences: SectionOccurrence[]
): Map<string, number> {
  const counts = new Map<string, number>()

  for (const occurrence of occurrences) {
    counts.set(occurrence.heading, (counts.get(occurrence.heading) ?? 0) + 1)
  }

  return counts
}

function findLastRepeatedSectionRunStart(text: string): number {
  const occurrences = getSectionOccurrences(text)
  const headingCounts = getHeadingCounts(occurrences)
  const lastRepeatedIndexes: number[] = []
  const seenHeadings = new Set<string>()

  for (let index = occurrences.length - 1; index >= 0; index--) {
    const occurrence = occurrences[index]
    const count = headingCounts.get(occurrence.heading) ?? 0

    if (
      count < MIN_REPEATED_SECTION_COUNT ||
      seenHeadings.has(occurrence.heading)
    ) {
      continue
    }

    seenHeadings.add(occurrence.heading)
    lastRepeatedIndexes.push(occurrence.index)
  }

  if (lastRepeatedIndexes.length === 0) {
    return -1
  }

  return Math.min(...lastRepeatedIndexes)
}

function collapseRepeatedSectionSnapshots(text: string): string {
  if (text.length < MIN_PREFIX_COLLAPSE_LENGTH) {
    return text
  }

  const lastRepeatedRunStart = findLastRepeatedSectionRunStart(text)
  if (lastRepeatedRunStart === -1) {
    return text
  }

  return text.slice(lastRepeatedRunStart)
}

function normalizeStoredMessageForLoad(message: Message): Message {
  let changed = false
  const versions = message.versions.map((version) => {
    const collapsedContent = collapseRepeatedSectionSnapshots(version.content)
    const content = truncateText(collapsedContent, MAX_LOADED_MESSAGE_CHARS)

    if (content === version.content && collapsedContent === version.content) {
      return version
    }

    changed = true
    return {
      ...version,
      content,
    }
  })

  const reasoning = message.reasoning
    ? {
        ...message.reasoning,
        content: truncateText(
          message.reasoning.content,
          MAX_LOADED_MESSAGE_CHARS
        ),
      }
    : undefined

  if (reasoning?.content !== message.reasoning?.content) {
    changed = true
  }

  const normalized = changed ? { ...message, versions, reasoning } : message

  if (!isAssistantMessagePending(normalized)) {
    return normalized
  }

  const hasContent = hasMessageContent(normalized)
  const hasReasoning = normalized.reasoning?.content.trim()

  if (!hasContent && !hasReasoning) {
    return normalized
  }

  const completedAt =
    normalized.completedAt ??
    normalized.reasoning?.completedAt ??
    normalized.startedAt ??
    normalized.createdAt ??
    Date.now()

  return completeAssistantTiming(
    {
      ...finalizeMessage(normalized),
      status: MESSAGE_STATUS.COMPLETE,
      isReasoningStreaming: false,
    },
    completedAt
  )
}

function trimMessagesByContentSize(messages: Message[]): Message[] {
  let totalSize = 0
  const result: Message[] = []

  for (let index = messages.length - 1; index >= 0; index--) {
    const message = messages[index]
    const messageSize = getMessageSize(message)

    if (
      result.length > 0 &&
      totalSize + messageSize > MAX_LOADED_MESSAGES_CHARS
    ) {
      break
    }

    totalSize += messageSize
    result.push(message)
  }

  return result.reverse()
}

/**
 * Load playground config from localStorage
 */
export function loadConfig(): Partial<PlaygroundConfig> {
  try {
    const saved = readStoredValue(STORAGE_KEYS.CONFIG)
    if (!saved) return {}

    return playgroundConfigSchema.parse(unwrapStoredValue(saved))
  } catch (error) {
    // eslint-disable-next-line no-console
    console.error('Failed to load config:', error)
  }
  return {}
}

/**
 * Save playground config to localStorage
 */
export function saveConfig(config: Partial<PlaygroundConfig>): void {
  try {
    const parsed = playgroundConfigSchema.parse(config)
    writeStoredValue(STORAGE_KEYS.CONFIG, parsed)
  } catch (error) {
    // eslint-disable-next-line no-console
    console.error('Failed to save config:', error)
  }
}

/**
 * Load parameter enabled state from localStorage
 */
export function loadParameterEnabled(): Partial<ParameterEnabled> {
  try {
    // 站长 2026-12 决定：参数开关一次性重置为全关，旧键里的开关不再读取。
    const legacyKey = getUserStorageKey(STORAGE_KEYS.LEGACY_PARAMETER_ENABLED)
    if (legacyKey) localStorage.removeItem(legacyKey)

    const saved = readStoredValue(STORAGE_KEYS.PARAMETER_ENABLED)
    if (!saved) return {}

    return parameterEnabledSchema.parse(unwrapStoredValue(saved))
  } catch (error) {
    // eslint-disable-next-line no-console
    console.error('Failed to load parameter enabled:', error)
  }
  return {}
}

/**
 * Save parameter enabled state to localStorage
 */
export function saveParameterEnabled(
  parameterEnabled: Partial<ParameterEnabled>
): void {
  try {
    const parsed = parameterEnabledSchema.parse(parameterEnabled)
    writeStoredValue(STORAGE_KEYS.PARAMETER_ENABLED, parsed)
  } catch (error) {
    // eslint-disable-next-line no-console
    console.error('Failed to save parameter enabled:', error)
  }
}

function splitLegacyContent(
  content: unknown,
  attachments: MessageAttachment[]
): string {
  if (typeof content === 'string') return content
  if (!Array.isArray(content)) return ''

  const texts: string[] = []
  for (const part of content as Array<Record<string, unknown>>) {
    if (part?.type === 'text' && typeof part.text === 'string') {
      texts.push(part.text)
    }
    const imageUrl = (part?.image_url as { url?: unknown } | undefined)?.url
    if (part?.type === 'image_url' && typeof imageUrl === 'string') {
      attachments.push({
        kind: 'image',
        name: `image-${attachments.length + 1}`,
        mediaType: imageUrl.match(/^data:([^;,]+)/)?.[1] ?? 'image/*',
        url: imageUrl,
      })
    }
  }
  return texts.join('\n')
}

/**
 * eflow 旧版消息：用户消息 content 可能是 [{type:'text'}, {type:'image_url'}]
 * 数组，统一成文本 + 图片附件。重新生成留下的多个版本照旧保留，当前版本
 * 是最后一个（与新版 activeVersion 缺省一致）。
 */
function migrateLegacyMessage(value: unknown): unknown {
  if (!value || typeof value !== 'object') return value
  const raw = value as Record<string, unknown>
  if (!Array.isArray(raw.versions) || raw.versions.length === 0) return value
  if (
    raw.versions.every(
      (version) =>
        typeof (version as { content?: unknown })?.content === 'string'
    )
  ) {
    return value
  }

  const attachments: MessageAttachment[] = []
  const lastIndex = raw.versions.length - 1
  const versions = raw.versions.map((version, index) => {
    const item = version as { id?: unknown; content?: unknown }
    // 附件只取当前版本，避免同一张图在多个版本里重复
    const text = splitLegacyContent(
      item?.content,
      index === lastIndex ? attachments : []
    )
    return {
      id: typeof item?.id === 'string' ? item.id : `v${index}`,
      content: text,
    }
  })

  return {
    ...raw,
    versions,
    ...(attachments.length > 0 ? { attachments } : {}),
  }
}

/**
 * Validate stored messages one by one; a corrupted entry is dropped instead
 * of discarding the whole conversation.
 */
function parseStoredMessages(values: unknown[]): Message[] {
  const messages: Message[] = []
  for (const value of values) {
    const parsed = storedMessageSchema.safeParse(migrateLegacyMessage(value))
    if (parsed.success) messages.push(parsed.data as Message)
  }
  return messages
}

function prepareLoadedMessages(messages: Message[]): Message[] {
  const normalized = messages.map(normalizeStoredMessageForLoad)
  return sanitizeMessagesOnLoad(
    trimMessagesByContentSize(trimMessages(normalized))
  )
}

/**
 * Messages saved by the single-conversation Playground, migrated into the
 * first session. `unreadable` means the old value exists but could not be
 * parsed; it is then kept as is.
 */
function loadLegacyMessages(): { messages: Message[]; unreadable: boolean } {
  try {
    const saved = readStoredMessagesValue()
    if (!saved) return { messages: [], unreadable: false }
    const value = unwrapStoredValue(saved)
    return Array.isArray(value)
      ? {
          messages: prepareLoadedMessages(parseStoredMessages(value)),
          unreadable: false,
        }
      : { messages: [], unreadable: true }
  } catch (error) {
    // eslint-disable-next-line no-console
    console.error('Failed to load legacy messages:', error)
    return { messages: [], unreadable: true }
  }
}

// ---------------------------------------------------------------------------
// 会话存储：按会话分键 playground_session:<用户 ID>:<会话 ID>
//
// - 只写有改动的会话（按对象引用判断），删除会话时删它自己的键。
// - 单个会话值不超过 MAX_STORED_SESSION_CHARS，全部会话合计不超过
//   MAX_STORED_SESSIONS_TOTAL_CHARS；超出或浏览器存储写满时先去掉图片 / PDF 数据重试，
//   仍写不进就报告失败，原来存着的那份保持不动。
// - 读不出来的值（JSON 损坏、格式不对）一律不删、不覆盖，只计数提示。
// - 旧格式（全部会话一个键 playground_sessions、更早的单会话 playground_messages）
//   在加载时迁移，迁移可重复执行，见 loadSessionState。
// ---------------------------------------------------------------------------

type ParsedStoredSession = ReturnType<typeof sessionSchema.parse>

export type SaveSessionsResult = 'saved' | 'saved-without-files' | 'failed'

export type LoadedSessionState = {
  store: SessionStore
  // 已存在分键里的会话及其存储大小（字符数）
  sizes: Map<string, number>
  // 仍留在旧格式键里、本次没能搬过来的会话（存储写满时）
  pendingLegacyIds: Set<string>
  // 读不出来、原样保留的存储值个数
  unreadable: number
  // 迁移时因存储写满去掉了图片 / PDF 数据
  savedWithoutFiles: boolean
}

export type SaveSessionsReport = {
  result: SaveSessionsResult
  failedIds: string[]
}

export type SessionPersister = {
  save: (store: SessionStore) => SaveSessionsReport
}

function getSessionKeyPrefix(): string | null {
  const base = getUserStorageKey(STORAGE_KEYS.SESSION)
  return base ? `${base}:` : null
}

function listSessionKeys(prefix: string): string[] {
  const keys: string[] = []
  for (let index = 0; index < localStorage.length; index++) {
    const key = localStorage.key(index)
    if (key?.startsWith(prefix)) keys.push(key)
  }
  return keys
}

function toLoadedSession(data: ParsedStoredSession): Session {
  return {
    ...data,
    messages: prepareLoadedMessages(parseStoredMessages(data.messages)),
  }
}

function parseStoredSession(raw: string): Session | null {
  try {
    const parsed = sessionSchema.safeParse(unwrapStoredValue(JSON.parse(raw)))
    return parsed.success ? toLoadedSession(parsed.data) : null
  } catch {
    return null
  }
}

function stripMessageFiles(messages: Message[]): Message[] {
  return messages.map((message) =>
    message.attachments?.some((attachment) => attachment.url)
      ? {
          ...message,
          attachments: message.attachments.map(
            ({ url: _url, ...attachment }) => attachment
          ),
        }
      : message
  )
}

function hasFileData(session: Session): boolean {
  return session.messages.some((message) =>
    message.attachments?.some((attachment) => attachment.url)
  )
}

function serializeSession(session: Session, withoutFiles: boolean): string {
  const messages = messagesSchema.parse(
    trimMessages(session.messages)
  ) as Message[]
  const data: Session = {
    id: session.id,
    title: session.title,
    createdAt: session.createdAt,
    updatedAt: session.updatedAt,
    messages: withoutFiles ? stripMessageFiles(messages) : messages,
  }
  if (session.systemPrompt !== undefined) {
    data.systemPrompt = session.systemPrompt
  }
  return JSON.stringify({ version: SESSION_STORAGE_VERSION, data })
}

/**
 * Write one session: full first, then without image / PDF data. `budget` is
 * the room left under the total cap; null (migration) means only the browser
 * quota applies, so old history is never refused by our own caps.
 */
function writeSessionValue(
  key: string,
  session: Session,
  budget: number | null
): { result: SaveSessionsResult; size: number } {
  for (const withoutFiles of [false, true]) {
    if (withoutFiles && !hasFileData(session)) break
    let value: string
    try {
      value = serializeSession(session, withoutFiles)
    } catch (error) {
      // eslint-disable-next-line no-console
      console.error('Failed to serialize session:', error)
      return { result: 'failed', size: 0 }
    }
    if (
      budget !== null &&
      (value.length > MAX_STORED_SESSION_CHARS || value.length > budget)
    ) {
      continue
    }
    try {
      localStorage.setItem(key, value)
      return {
        result: withoutFiles ? 'saved-without-files' : 'saved',
        size: value.length,
      }
    } catch {
      // QuotaExceededError：再试去掉文件数据的版本
    }
  }
  return { result: 'failed', size: 0 }
}

type LegacySessionItems = {
  key: string | null
  items: unknown[]
  unreadable: boolean
}

function readLegacySessionItems(): LegacySessionItems {
  const key = getUserStorageKey(STORAGE_KEYS.SESSIONS)
  const saved = key ? localStorage.getItem(key) : null
  if (!key || !saved) return { key, items: [], unreadable: false }
  try {
    const value = unwrapStoredValue(JSON.parse(saved))
    if (Array.isArray(value)) return { key, items: value, unreadable: false }
  } catch {
    // 损坏的旧数据原样保留
  }
  return { key, items: [], unreadable: true }
}

function getLegacyItemId(item: unknown): string | null {
  const id = (item as { id?: unknown } | null)?.id
  return typeof id === 'string' ? id : null
}

/**
 * Rewrite the old all-in-one key with only the given items, or remove it when
 * nothing is left. Writing a smaller value frees space for the per-session keys.
 */
function writeLegacySessionItems(key: string, items: unknown[]): void {
  try {
    if (items.length === 0) {
      localStorage.removeItem(key)
    } else {
      localStorage.setItem(
        key,
        JSON.stringify({ version: STORAGE_VERSION, data: items })
      )
    }
  } catch (error) {
    // eslint-disable-next-line no-console
    console.error('Failed to compact legacy sessions:', error)
  }
}

/**
 * Drop sessions that now live in per-session keys (or were deleted) from the
 * old all-in-one key.
 */
function removeLegacySessions(ids: ReadonlySet<string>): void {
  const legacy = readLegacySessionItems()
  if (!legacy.key || legacy.unreadable) return
  const kept = legacy.items.filter((item) => {
    const id = getLegacyItemId(item)
    return id === null || !ids.has(id)
  })
  if (kept.length !== legacy.items.length) {
    writeLegacySessionItems(legacy.key, kept)
  }
}

/**
 * Load every session plus the active id, migrating older layouts:
 *
 * 1. Per-session keys are read first; unreadable values are counted and left
 *    untouched.
 * 2. Sessions still in the old all-in-one key are moved one by one. When the
 *    browser storage is full, the old key is first rewritten without the
 *    sessions already moved (freeing their space) and the write is retried;
 *    if it still fails, migration stops and the rest stays in the old key for
 *    the next load. Every session always has at least one complete copy, and
 *    running the migration again continues where it stopped (per-session keys
 *    win over the old key).
 * 3. With no sessions at all, the single-conversation messages become the
 *    first session.
 *
 * Always returns at least one session.
 */
export function loadSessionState(): LoadedSessionState {
  const sizes = new Map<string, number>()
  const pendingLegacyIds = new Set<string>()
  const prefix = getSessionKeyPrefix()
  if (!prefix) {
    return {
      store: createSessionStore(),
      sizes,
      pendingLegacyIds,
      unreadable: 0,
      savedWithoutFiles: false,
    }
  }

  let unreadable = 0
  let savedWithoutFiles = false
  const sessions: Session[] = []
  const seen = new Set<string>()

  for (const key of listSessionKeys(prefix)) {
    const raw = localStorage.getItem(key)
    if (raw === null) continue
    const session = parseStoredSession(raw)
    if (!session || `${prefix}${session.id}` !== key || seen.has(session.id)) {
      unreadable++
      continue
    }
    seen.add(session.id)
    sessions.push(session)
    sizes.set(session.id, raw.length)
  }

  const legacy = readLegacySessionItems()
  if (legacy.unreadable) unreadable++
  if (legacy.key && legacy.items.length > 0) {
    const legacyKey = legacy.key
    const unmoved: unknown[] = []
    // 旧键里还躺着、但已经有分键副本的会话数；大于 0 时重写旧键能腾出空间
    let movedButStillInLegacy = 0
    let stopped = false

    legacy.items.forEach((item, index) => {
      const parsed = sessionSchema.safeParse(item)
      if (!parsed.success) {
        // 单个旧会话读不出来：留在旧键里，不丢
        unreadable++
        unmoved.push(item)
        return
      }
      // 上次迁移中途停下时已经搬过的，以分键里的为准
      if (seen.has(parsed.data.id)) {
        movedButStillInLegacy++
        return
      }

      const session = toLoadedSession(parsed.data)
      seen.add(session.id)
      sessions.push(session)
      if (stopped) {
        unmoved.push(item)
        pendingLegacyIds.add(session.id)
        return
      }

      const key = `${prefix}${session.id}`
      let written = writeSessionValue(key, session, null)
      if (written.result === 'failed' && movedButStillInLegacy > 0) {
        writeLegacySessionItems(legacyKey, [
          ...unmoved,
          ...legacy.items.slice(index),
        ])
        movedButStillInLegacy = 0
        written = writeSessionValue(key, session, null)
      }
      if (written.result === 'failed') {
        stopped = true
        unmoved.push(item)
        pendingLegacyIds.add(session.id)
        return
      }
      if (written.result === 'saved-without-files') savedWithoutFiles = true
      sizes.set(session.id, written.size)
      movedButStillInLegacy++
    })

    // 一个都没搬走（全读不出或一开始就写满）时旧键原样不动
    if (unmoved.length !== legacy.items.length) {
      writeLegacySessionItems(legacyKey, unmoved)
    }
  }

  if (sessions.length === 0) {
    const legacyMessages = loadLegacyMessages()
    const store = createSessionStore(legacyMessages.messages)
    if (legacyMessages.unreadable) {
      // 读不出的单会话旧数据原样保留，新会话等用户有改动时再写
      return {
        store,
        sizes,
        pendingLegacyIds,
        unreadable: unreadable + 1,
        savedWithoutFiles,
      }
    }
    if (legacyMessages.messages.length === 0) {
      return { store, sizes, pendingLegacyIds, unreadable, savedWithoutFiles }
    }
    const [session] = store.sessions
    const written = writeSessionValue(`${prefix}${session.id}`, session, null)
    if (written.result !== 'failed') {
      sizes.set(session.id, written.size)
      if (written.result === 'saved-without-files') savedWithoutFiles = true
      removeStoredValue(STORAGE_KEYS.MESSAGES)
    }
    return { store, sizes, pendingLegacyIds, unreadable, savedWithoutFiles }
  }

  sessions.sort((a, b) => b.updatedAt - a.updatedAt)
  const savedActive = readStoredActiveSessionId()
  const activeId = sessions.some((session) => session.id === savedActive)
    ? (savedActive as string)
    : sessions[0].id

  return {
    store: { sessions, activeId },
    sizes,
    pendingLegacyIds,
    unreadable,
    savedWithoutFiles,
  }
}

/**
 * Load all sessions and the active one (see loadSessionState).
 */
export function loadSessions(): SessionStore {
  return loadSessionState().store
}

/**
 * eflow 旧版直接存裸字符串，新版存 envelope；两种都认。
 */
function readStoredActiveSessionId(): string | null {
  const key = getUserStorageKey(STORAGE_KEYS.ACTIVE_SESSION)
  if (!key) return null
  const saved = localStorage.getItem(key)
  if (!saved) return null

  try {
    const value = unwrapStoredValue(JSON.parse(saved))
    return typeof value === 'string' ? value : null
  } catch {
    return saved
  }
}

/**
 * Persists sessions into per-session keys. Only sessions whose object changed
 * since the last successful write are written; deleted sessions lose their
 * key. Values that could not be read at load time are never touched because
 * the persister only removes keys it has loaded or written itself.
 */
export function createSessionPersister(
  loaded?: LoadedSessionState
): SessionPersister {
  const persisted = new Map<string, Session>()
  const sizes = new Map(loaded?.sizes ?? [])
  const pendingLegacy = new Set(loaded?.pendingLegacyIds ?? [])
  for (const session of loaded?.store.sessions ?? []) {
    if (sizes.has(session.id) || pendingLegacy.has(session.id)) {
      persisted.set(session.id, session)
    }
  }
  let persistedActiveId: string | null = null

  const totalSize = () =>
    [...sizes.values()].reduce((total, size) => total + size, 0)

  return {
    save(store) {
      const prefix = getSessionKeyPrefix()
      if (!prefix) return { result: 'saved', failedIds: [] }

      const ids = new Set(store.sessions.map((session) => session.id))
      for (const id of [...sizes.keys()]) {
        if (ids.has(id)) continue
        localStorage.removeItem(`${prefix}${id}`)
        sizes.delete(id)
        persisted.delete(id)
      }

      let result: SaveSessionsResult = 'saved'
      const failedIds: string[] = []
      for (const session of store.sessions) {
        if (persisted.get(session.id) === session) continue
        const otherSizes = totalSize() - (sizes.get(session.id) ?? 0)
        const written = writeSessionValue(
          `${prefix}${session.id}`,
          session,
          MAX_STORED_SESSIONS_TOTAL_CHARS - otherSizes
        )
        if (written.result === 'failed') {
          result = 'failed'
          failedIds.push(session.id)
          continue
        }
        if (written.result === 'saved-without-files' && result === 'saved') {
          result = 'saved-without-files'
        }
        sizes.set(session.id, written.size)
        persisted.set(session.id, session)
      }

      // 旧格式键里还没搬走的会话：已写进分键或已被删除的，从旧键里去掉
      if (pendingLegacy.size > 0) {
        const resolved = new Set(
          [...pendingLegacy].filter((id) => sizes.has(id) || !ids.has(id))
        )
        if (resolved.size > 0) {
          removeLegacySessions(resolved)
          for (const id of resolved) pendingLegacy.delete(id)
        }
      }

      if (store.activeId !== persistedActiveId) {
        try {
          writeStoredValue(STORAGE_KEYS.ACTIVE_SESSION, store.activeId)
          persistedActiveId = store.activeId
        } catch {
          // 当前会话 ID 写不进去不影响会话内容
        }
      }

      return { result, failedIds }
    },
  }
}

/**
 * Persist every session of the store (one-off; the playground keeps a
 * persister so only changed sessions are written).
 */
export function saveSessions(store: SessionStore): SaveSessionsResult {
  return createSessionPersister().save(store).result
}

/**
 * Load system prompt presets (shared by all sessions)
 */
export function loadSystemPresets(): SystemPreset[] {
  try {
    const saved = readStoredValue(STORAGE_KEYS.SYSTEM_PRESETS)
    const value = saved ? unwrapStoredValue(saved) : null
    if (!Array.isArray(value)) return []
    return value.flatMap((item) => {
      const parsed = systemPresetSchema.safeParse(item)
      return parsed.success ? [parsed.data] : []
    })
  } catch (error) {
    // eslint-disable-next-line no-console
    console.error('Failed to load system presets:', error)
  }
  return []
}

export function saveSystemPresets(presets: SystemPreset[]): void {
  try {
    writeStoredValue(STORAGE_KEYS.SYSTEM_PRESETS, presets)
  } catch (error) {
    // eslint-disable-next-line no-console
    console.error('Failed to save system presets:', error)
  }
}

function removeStoredValue(baseKey: string): void {
  const key = getUserStorageKey(baseKey)
  if (key) localStorage.removeItem(key)
}

/**
 * Clear the signed-in user's playground data
 */
export function clearPlaygroundData(): void {
  try {
    const prefix = getSessionKeyPrefix()
    if (prefix) {
      for (const key of listSessionKeys(prefix)) localStorage.removeItem(key)
    }
    for (const baseKey of Object.values(STORAGE_KEYS)) {
      removeStoredValue(baseKey)
    }
  } catch (error) {
    // eslint-disable-next-line no-console
    console.error('Failed to clear playground data:', error)
  }
}
