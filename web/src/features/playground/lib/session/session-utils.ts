import { nanoid } from 'nanoid'
import {
  DEFAULT_SESSION_TITLE,
  MAX_SESSIONS,
  MESSAGE_ROLES,
  MESSAGE_STATUS,
} from '../../constants'
import type { Message, Session } from '../../types'
import { getMessageContent } from '../message/message-utils'

const MAX_SESSION_TITLE_LENGTH = 30

export type SessionStore = {
  sessions: Session[]
  activeId: string
}

/**
 * Title from the first user message (one line, at most 30 chars).
 */
export function deriveSessionTitle(messages: Message[]): string {
  const firstUser = messages.find(
    (message) => message.from === MESSAGE_ROLES.USER
  )
  const text = firstUser
    ? getMessageContent(firstUser).replace(/\s+/g, ' ').trim()
    : ''
  if (!text) return DEFAULT_SESSION_TITLE

  return text.length > MAX_SESSION_TITLE_LENGTH
    ? `${text.slice(0, MAX_SESSION_TITLE_LENGTH)}…`
    : text
}

export function createSession(
  messages: Message[] = [],
  now: number = Date.now()
): Session {
  return {
    id: nanoid(),
    title: deriveSessionTitle(messages),
    createdAt: now,
    updatedAt: now,
    messages,
  }
}

export function createSessionStore(messages: Message[] = []): SessionStore {
  const session = createSession(messages)
  return { sessions: [session], activeId: session.id }
}

export function getActiveSession(store: SessionStore): Session | undefined {
  return (
    store.sessions.find((session) => session.id === store.activeId) ??
    store.sessions[0]
  )
}

/**
 * Whether a message change is conversation activity that should move the
 * session to the top of the sidebar: a newly sent message, a new answer
 * version (regenerate / edit and resend), or an answer that just finished.
 * Switching versions, deleting, trimming or editing in place is not.
 */
export function hasConversationActivity(
  previous: Message[],
  next: Message[]
): boolean {
  const previousByKey = new Map(
    previous.map((message) => [message.key, message])
  )
  return next.some((message) => {
    const before = previousByKey.get(message.key)
    if (!before) return true
    if (message.versions.length > before.versions.length) return true
    const wasRunning =
      before.status === MESSAGE_STATUS.LOADING ||
      before.status === MESSAGE_STATUS.STREAMING
    const isFinished =
      message.status === MESSAGE_STATUS.COMPLETE ||
      message.status === MESSAGE_STATUS.ERROR
    return wasRunning && isFinished
  })
}

/**
 * Replace the active session's messages. The title is derived only while the
 * session still carries the placeholder title, so manual renames stick.
 * `updatedAt` (sidebar order and time) only moves on conversation activity.
 */
export function updateActiveSessionMessages(
  store: SessionStore,
  messages: Message[],
  now: number = Date.now()
): SessionStore {
  const active = getActiveSession(store)
  if (!active) return store

  return {
    ...store,
    sessions: store.sessions.map((session) =>
      session.id === active.id
        ? {
            ...session,
            messages,
            updatedAt: hasConversationActivity(session.messages, messages)
              ? now
              : session.updatedAt,
            title:
              session.title === DEFAULT_SESSION_TITLE
                ? deriveSessionTitle(messages)
                : session.title,
          }
        : session
    ),
  }
}

/**
 * Start a new session. An empty active session is reused instead of piling
 * up blank sessions.
 */
export function addSession(store: SessionStore): SessionStore {
  const active = getActiveSession(store)
  if (active && active.messages.length === 0) return store

  const session = createSession()
  return { sessions: [session, ...store.sessions], activeId: session.id }
}

export type AddSessionResult = {
  store: SessionStore
  // 超过会话数上限时被删掉的最早会话
  evicted: Session | null
}

/**
 * Start a new session within the session limit: when the limit is exceeded
 * the least recently updated session is removed (at most one per call, so
 * history migrated from before the limit is never dropped in bulk).
 */
export function addSessionWithLimit(
  store: SessionStore,
  limit: number = MAX_SESSIONS
): AddSessionResult {
  const next = addSession(store)
  if (next === store || next.sessions.length <= limit) {
    return { store: next, evicted: null }
  }

  const oldest = getSortedSessions(
    next.sessions.filter((session) => session.id !== next.activeId)
  ).at(-1)
  if (!oldest) return { store: next, evicted: null }

  return {
    store: {
      ...next,
      sessions: next.sessions.filter((session) => session.id !== oldest.id),
    },
    evicted: oldest,
  }
}

export function switchSession(store: SessionStore, id: string): SessionStore {
  if (id === store.activeId) return store
  if (!store.sessions.some((session) => session.id === id)) return store
  return { ...store, activeId: id }
}

/**
 * Delete a session; the store always keeps at least one session.
 */
export function removeSession(store: SessionStore, id: string): SessionStore {
  const remaining = store.sessions.filter((session) => session.id !== id)
  if (remaining.length === 0) return createSessionStore()

  const activeId =
    store.activeId === id ? getSortedSessions(remaining)[0].id : store.activeId
  return { sessions: remaining, activeId }
}

// 改名只改标题，不算会话活动，不改排序
export function renameSession(
  store: SessionStore,
  id: string,
  title: string
): SessionStore {
  const nextTitle = title.trim()
  if (!nextTitle) return store

  return {
    ...store,
    sessions: store.sessions.map((session) =>
      session.id === id ? { ...session, title: nextTitle } : session
    ),
  }
}

// 改系统提示词（每次按键都会调用）不算会话活动，不改排序
export function setActiveSystemPrompt(
  store: SessionStore,
  systemPrompt: string
): SessionStore {
  const active = getActiveSession(store)
  if (!active) return store

  return {
    ...store,
    sessions: store.sessions.map((session) =>
      session.id === active.id ? { ...session, systemPrompt } : session
    ),
  }
}

/**
 * Sessions ordered for the sidebar: most recently updated first.
 */
export function getSortedSessions(sessions: Session[]): Session[] {
  return [...sessions].sort((a, b) => b.updatedAt - a.updatedAt)
}

/**
 * Case-insensitive match on the title and every message's text.
 */
export function sessionMatchesQuery(session: Session, query: string): boolean {
  const q = query.trim().toLowerCase()
  if (!q) return true
  if (session.title.toLowerCase().includes(q)) return true
  return session.messages.some((message) =>
    getMessageContent(message).toLowerCase().includes(q)
  )
}
