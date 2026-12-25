import assert from 'node:assert/strict'
import { afterEach, beforeEach, describe, test } from 'node:test'
import { useAuthStore } from '@/stores/auth-store'
import { STORAGE_KEYS } from '../../../constants'
import type { Message, Session } from '../../../types'
import { getMessageContent } from '../../message/message-utils'
import {
  createSessionStore,
  updateActiveSessionMessages,
  type SessionStore,
} from '../../session/session-utils'
import {
  clearPlaygroundData,
  createSessionPersister,
  loadConfig,
  loadParameterEnabled,
  loadSessionState,
  loadSessions,
  loadSystemPresets,
  saveConfig,
  saveParameterEnabled,
  saveSessions,
  saveSystemPresets,
} from '../storage'
import {
  MAX_STORED_SESSION_CHARS,
  MAX_STORED_SESSIONS_TOTAL_CHARS,
} from '../storage-schema'

// localStorage stand-in whose quota covers all values together, like a browser.
class MemoryStorage {
  private data = new Map<string, string>()
  quotaChars = Number.POSITIVE_INFINITY
  writes: string[] = []

  get length() {
    return this.data.size
  }
  key(index: number) {
    return [...this.data.keys()][index] ?? null
  }
  getItem(key: string) {
    return this.data.get(key) ?? null
  }
  setItem(key: string, value: string) {
    const others = this.usedChars() - (this.data.get(key)?.length ?? 0)
    if (others + String(value).length > this.quotaChars) {
      throw new Error('QuotaExceededError')
    }
    this.data.set(key, String(value))
    this.writes.push(key)
  }
  removeItem(key: string) {
    this.data.delete(key)
  }
  clear() {
    this.data.clear()
    this.writes = []
  }
  usedChars() {
    let total = 0
    for (const value of this.data.values()) total += value.length
    return total
  }
}

const storage = new MemoryStorage()
Object.defineProperty(globalThis, 'localStorage', {
  value: storage,
  configurable: true,
})

const messages: Message[] = [
  {
    key: 'a-chat',
    from: 'user',
    versions: [{ id: 'a-version', content: 'Account A private chat' }],
  },
]

function signIn(id: number) {
  useAuthStore.getState().auth.setUser({ id, username: `u${id}`, role: 1 })
}

function signOut() {
  useAuthStore.getState().auth.reset()
}

function sessionKey(userId: number, sessionId: string) {
  return `${STORAGE_KEYS.SESSION}:${userId}:${sessionId}`
}

function legacySession(id: string, text: string, updatedAt = 1) {
  return {
    id,
    title: id,
    createdAt: 1,
    updatedAt,
    messages: [
      { key: `${id}-u`, from: 'user', versions: [{ id: 'v', content: text }] },
    ],
  }
}

function sessionWith(id: string, text: string, extra: Partial<Session> = {}) {
  return {
    id,
    title: id,
    createdAt: 1,
    updatedAt: 1,
    messages: [
      {
        key: `${id}-u`,
        from: 'user',
        versions: [{ id: 'v', content: text }],
      },
    ],
    ...extra,
  } satisfies Session
}

beforeEach(() => {
  storage.clear()
  storage.quotaChars = Number.POSITIVE_INFINITY
  signOut()
})

afterEach(() => {
  storage.clear()
  signOut()
})

describe('account isolation and legacy data', () => {
  test('switching accounts isolates config, sessions, presets and parameter toggles', () => {
    signIn(1)
    saveConfig({ model: 'account-a-model' })
    saveSessions(createSessionStore(messages))
    saveParameterEnabled({ temperature: true })
    saveSystemPresets([{ id: 'p1', name: 'A preset', content: 'Be brief' }])

    signOut()
    signIn(2)
    assert.deepEqual(loadConfig(), {})
    assert.deepEqual(loadSessions().sessions[0].messages, [])
    assert.deepEqual(loadParameterEnabled(), {})
    assert.deepEqual(loadSystemPresets(), [])
    saveConfig({ model: 'account-b-model' })

    signIn(1)
    assert.deepEqual(loadConfig(), { model: 'account-a-model' })
    assert.deepEqual(loadSessions().sessions[0].messages, messages)
    assert.deepEqual(loadParameterEnabled(), { temperature: true })
    assert.equal(loadSystemPresets()[0]?.name, 'A preset')

    clearPlaygroundData()
    assert.deepEqual(loadConfig(), {})
    assert.deepEqual(loadSystemPresets(), [])
    assert.deepEqual(loadSessions().sessions[0].messages, [])
    signIn(2)
    assert.deepEqual(loadConfig(), { model: 'account-b-model' })
  })

  // 站长 2026-12 决定：参数开关一次性重置为全关，旧键里存的开关（含用户手动开启的）不再生效。
  test('parameter toggles saved under the old key are reset once and the old key is removed', () => {
    signIn(1)
    const legacyKey = `${STORAGE_KEYS.LEGACY_PARAMETER_ENABLED}:1`
    storage.setItem(
      legacyKey,
      JSON.stringify({ version: 1, data: { temperature: true, top_p: true } })
    )

    assert.deepEqual(loadParameterEnabled(), {})
    assert.equal(storage.getItem(legacyKey), null)

    saveParameterEnabled({ seed: true })
    assert.deepEqual(
      loadParameterEnabled(),
      { seed: true },
      'toggles saved after the reset are kept'
    )
  })

  test('legacy global data is removed instead of assigned to the first signed-in account', () => {
    storage.setItem(STORAGE_KEYS.CONFIG, JSON.stringify({ model: 'legacy' }))
    storage.setItem(STORAGE_KEYS.MESSAGES, JSON.stringify(messages))
    storage.setItem(STORAGE_KEYS.SESSIONS, JSON.stringify([]))
    signIn(2)

    assert.deepEqual(loadConfig(), {})
    assert.deepEqual(loadSessions().sessions[0].messages, [])
    for (const key of Object.values(STORAGE_KEYS)) {
      assert.equal(storage.getItem(key), null)
    }
  })

  test('storage calls without a signed-in user do not persist shared data', () => {
    saveConfig({ model: 'signed-out-model' })
    saveSessions(createSessionStore(messages))
    saveParameterEnabled({ temperature: true })
    saveSystemPresets([{ id: 'p1', name: 'x', content: 'y' }])

    assert.deepEqual(loadConfig(), {})
    assert.equal(storage.length, 0)
  })
})

describe('migration from older layouts', () => {
  test('single-conversation messages migrate into the first session', () => {
    signIn(3)
    storage.setItem(
      `${STORAGE_KEYS.MESSAGES}:3`,
      JSON.stringify({ version: 1, data: messages })
    )

    const store = loadSessions()
    assert.equal(store.sessions.length, 1)
    assert.deepEqual(store.sessions[0].messages, messages)
    assert.equal(store.sessions[0].title, 'Account A private chat')
    assert.equal(storage.getItem(`${STORAGE_KEYS.MESSAGES}:3`), null)
    assert.ok(storage.getItem(sessionKey(3, store.sessions[0].id)))
    assert.deepEqual(loadSessions().sessions[0].messages, messages)
  })

  test('previous eflow sessions keep regenerated versions and multimodal images', () => {
    signIn(4)
    storage.setItem(
      `${STORAGE_KEYS.SESSIONS}:4`,
      JSON.stringify([
        {
          id: 's1',
          title: 'Old chat',
          createdAt: 1,
          updatedAt: 2,
          systemPrompt: 'Be brief',
          messages: [
            {
              key: 'u1',
              from: 'user',
              versions: [
                {
                  id: 'v1',
                  content: [
                    { type: 'text', text: 'What is this?' },
                    {
                      type: 'image_url',
                      image_url: { url: 'data:image/png;base64,AAAA' },
                    },
                  ],
                },
              ],
            },
            {
              key: 'a1',
              from: 'assistant',
              status: 'complete',
              streamingVisible: 'transient',
              versions: [
                { id: 'old', content: 'First answer' },
                { id: 'new', content: 'Regenerated answer' },
              ],
            },
            { broken: true },
          ],
        },
      ])
    )
    // 旧版直接存裸字符串
    storage.setItem(`${STORAGE_KEYS.ACTIVE_SESSION}:4`, 's1')

    const store = loadSessions()
    assert.equal(store.activeId, 's1')
    const [session] = store.sessions
    assert.equal(session.systemPrompt, 'Be brief')
    assert.equal(session.messages.length, 2)
    assert.deepEqual(session.messages[0].versions, [
      { id: 'v1', content: 'What is this?' },
    ])
    assert.deepEqual(session.messages[0].attachments, [
      {
        kind: 'image',
        name: 'image-1',
        mediaType: 'image/png',
        url: 'data:image/png;base64,AAAA',
      },
    ])
    assert.deepEqual(session.messages[1].versions, [
      { id: 'old', content: 'First answer' },
      { id: 'new', content: 'Regenerated answer' },
    ])
    assert.equal(getMessageContent(session.messages[1]), 'Regenerated answer')
    assert.equal('streamingVisible' in session.messages[1], false)

    // Moved to its own key; the old all-in-one key is gone.
    assert.equal(storage.getItem(`${STORAGE_KEYS.SESSIONS}:4`), null)
    assert.ok(storage.getItem(sessionKey(4, 's1')))
    assert.deepEqual(loadSessions(), store)
  })

  test('all-in-one sessions move to per-session keys, envelope format included', () => {
    signIn(7)
    storage.setItem(
      `${STORAGE_KEYS.SESSIONS}:7`,
      JSON.stringify({
        version: 1,
        data: [legacySession('s1', 'one', 1), legacySession('s2', 'two', 2)],
      })
    )

    const state = loadSessionState()
    assert.deepEqual(
      state.store.sessions.map((session) => session.id),
      ['s2', 's1']
    )
    assert.equal(state.unreadable, 0)
    assert.equal(state.pendingLegacyIds.size, 0)
    assert.equal(storage.getItem(`${STORAGE_KEYS.SESSIONS}:7`), null)
    assert.ok(storage.getItem(sessionKey(7, 's1')))
    assert.ok(storage.getItem(sessionKey(7, 's2')))
  })

  test('migration frees the old key while moving when storage is nearly full', () => {
    signIn(9)
    const items = ['s1', 's2', 's3'].map((id) =>
      legacySession(id, id.repeat(500))
    )
    storage.setItem(`${STORAGE_KEYS.SESSIONS}:9`, JSON.stringify(items))
    // Room for the old key plus roughly one more session.
    storage.quotaChars = storage.usedChars() + 1600

    const state = loadSessionState()
    assert.equal(state.store.sessions.length, 3)
    assert.equal(state.pendingLegacyIds.size, 0)
    assert.equal(storage.getItem(`${STORAGE_KEYS.SESSIONS}:9`), null)
    for (const id of ['s1', 's2', 's3']) {
      assert.ok(storage.getItem(sessionKey(9, id)), id)
    }
  })

  test('migration that cannot write stops without losing anything and resumes on the next load', () => {
    signIn(10)
    const items = ['s1', 's2', 's3'].map((id) =>
      legacySession(id, id.repeat(500))
    )
    const legacyValue = JSON.stringify(items)
    storage.setItem(`${STORAGE_KEYS.SESSIONS}:10`, legacyValue)
    storage.quotaChars = storage.usedChars() + 100

    const stopped = loadSessionState()
    // Everything is still visible, nothing was moved, the old key is untouched.
    assert.equal(stopped.store.sessions.length, 3)
    assert.equal(stopped.pendingLegacyIds.size, 3)
    assert.equal(storage.getItem(`${STORAGE_KEYS.SESSIONS}:10`), legacyValue)

    // Deleting a session that is still in the old key also removes it there.
    storage.quotaChars = Number.POSITIVE_INFINITY
    const persister = createSessionPersister(stopped)
    persister.save({
      ...stopped.store,
      sessions: stopped.store.sessions.filter((session) => session.id !== 's3'),
    })
    const remaining = JSON.parse(
      storage.getItem(`${STORAGE_KEYS.SESSIONS}:10`) ?? '{}'
    ) as { data: Array<{ id: string }> }
    assert.deepEqual(
      remaining.data.map((item) => item.id),
      ['s1', 's2']
    )

    // The next load carries on.
    const resumed = loadSessionState()
    assert.deepEqual(
      resumed.store.sessions.map((session) => session.id).sort(),
      ['s1', 's2']
    )
    assert.equal(resumed.pendingLegacyIds.size, 0)
    assert.equal(storage.getItem(`${STORAGE_KEYS.SESSIONS}:10`), null)
    assert.equal(loadSessionState().store.sessions.length, 2)
  })

  test('a session already moved wins over its copy left in the old key', () => {
    signIn(11)
    storage.setItem(
      sessionKey(11, 's1'),
      JSON.stringify({ version: 2, data: sessionWith('s1', 'new copy') })
    )
    storage.setItem(
      `${STORAGE_KEYS.SESSIONS}:11`,
      JSON.stringify([legacySession('s1', 'old copy')])
    )

    const store = loadSessions()
    assert.equal(store.sessions.length, 1)
    assert.equal(getMessageContent(store.sessions[0].messages[0]), 'new copy')
    assert.equal(storage.getItem(`${STORAGE_KEYS.SESSIONS}:11`), null)
  })
})

describe('unreadable data is never overwritten', () => {
  test('a broken per-session value is reported and left untouched by saves', () => {
    signIn(12)
    storage.setItem(sessionKey(12, 'bad'), '{oops')
    storage.setItem(
      sessionKey(12, 's1'),
      JSON.stringify({ version: 2, data: sessionWith('s1', 'kept') })
    )

    const state = loadSessionState()
    assert.equal(state.unreadable, 1)
    assert.deepEqual(
      state.store.sessions.map((session) => session.id),
      ['s1']
    )

    const persister = createSessionPersister(state)
    persister.save(
      updateActiveSessionMessages(state.store, [
        ...state.store.sessions[0].messages,
        ...messages,
      ])
    )
    persister.save(createSessionStore())
    assert.equal(storage.getItem(sessionKey(12, 'bad')), '{oops')
    assert.equal(storage.getItem(sessionKey(12, 's1')), null)
  })

  test('a broken all-in-one key is kept as is and new sessions go to their own keys', () => {
    signIn(13)
    storage.setItem(`${STORAGE_KEYS.SESSIONS}:13`, '[{"id":')

    const state = loadSessionState()
    assert.equal(state.unreadable, 1)
    assert.deepEqual(state.store.sessions[0].messages, [])

    const persister = createSessionPersister(state)
    const next = updateActiveSessionMessages(state.store, messages)
    assert.equal(persister.save(next).result, 'saved')
    assert.equal(storage.getItem(`${STORAGE_KEYS.SESSIONS}:13`), '[{"id":')
    assert.deepEqual(loadSessions().sessions[0].messages, messages)
  })

  test('broken single sessions inside the old key stay there', () => {
    signIn(14)
    storage.setItem(
      `${STORAGE_KEYS.SESSIONS}:14`,
      JSON.stringify([legacySession('s1', 'fine'), { id: 7, title: null }])
    )

    const state = loadSessionState()
    assert.equal(state.unreadable, 1)
    assert.equal(state.store.sessions.length, 1)
    const left = JSON.parse(
      storage.getItem(`${STORAGE_KEYS.SESSIONS}:14`) ?? '{}'
    ) as { data: unknown[] }
    assert.deepEqual(left.data, [{ id: 7, title: null }])
  })
})

describe('per-session persistence', () => {
  test('only changed sessions are written and deleted sessions lose their key', () => {
    signIn(15)
    const first = createSessionStore(messages)
    const persister = createSessionPersister()
    persister.save(first)
    const firstId = first.activeId

    const second: SessionStore = {
      sessions: [sessionWith('s2', 'second'), ...first.sessions],
      activeId: 's2',
    }
    storage.writes = []
    persister.save(second)
    assert.deepEqual(
      storage.writes.filter((key) =>
        key.startsWith(STORAGE_KEYS.SESSION + ':')
      ),
      [sessionKey(15, 's2')]
    )

    storage.writes = []
    persister.save({ sessions: [second.sessions[0]], activeId: 's2' })
    assert.deepEqual(storage.writes, [])
    assert.equal(storage.getItem(sessionKey(15, firstId)), null)
    assert.ok(storage.getItem(sessionKey(15, 's2')))
  })

  test('answer versions and their state survive a save and reload', () => {
    signIn(6)
    const store = createSessionStore([
      {
        key: 'a1',
        from: 'assistant',
        status: 'complete',
        durationMs: 1200,
        activeVersion: 0,
        versions: [
          { id: 'v1', content: 'First' },
          {
            id: 'v2',
            content: 'Second',
            parentId: 'q2',
            state: {
              status: 'complete',
              durationMs: 3400,
              reasoning: { content: 'Thought', duration: 2 },
            },
          },
        ],
      },
    ])

    assert.equal(saveSessions(store), 'saved')
    const [message] = loadSessions().sessions[0].messages
    assert.equal(message.activeVersion, 0)
    assert.equal(getMessageContent(message), 'First')
    assert.equal(message.versions[1].parentId, 'q2')
    assert.deepEqual(message.versions[1].state, {
      status: 'complete',
      durationMs: 3400,
      reasoning: { content: 'Thought', duration: 2 },
    })
  })

  test('when storage is full, file data is dropped but text history is kept', () => {
    signIn(5)
    const bigImage = `data:image/png;base64,${'A'.repeat(5000)}`
    const store = createSessionStore([
      {
        key: 'u1',
        from: 'user',
        versions: [{ id: 'v1', content: 'Look at this' }],
        attachments: [
          {
            kind: 'image',
            name: 'a.png',
            mediaType: 'image/png',
            url: bigImage,
          },
          {
            kind: 'text',
            name: 'notes.txt',
            mediaType: 'text/plain',
            text: 'hi',
          },
        ],
      },
    ])
    storage.quotaChars = 2000

    assert.equal(saveSessions(store), 'saved-without-files')
    const [message] = loadSessions().sessions[0].messages
    assert.equal(message.versions[0].content, 'Look at this')
    assert.deepEqual(message.attachments, [
      { kind: 'image', name: 'a.png', mediaType: 'image/png' },
      { kind: 'text', name: 'notes.txt', mediaType: 'text/plain', text: 'hi' },
    ])
  })

  test('a full browser storage reports failure and keeps the last stored copy', () => {
    signIn(16)
    const persister = createSessionPersister()
    const store: SessionStore = {
      sessions: [sessionWith('s1', 'short')],
      activeId: 's1',
    }
    assert.equal(persister.save(store).result, 'saved')
    const stored = storage.getItem(sessionKey(16, 's1'))

    storage.quotaChars = storage.usedChars() + 10
    const grown: SessionStore = {
      sessions: [sessionWith('s1', 'x'.repeat(500))],
      activeId: 's1',
    }
    assert.deepEqual(persister.save(grown), {
      result: 'failed',
      failedIds: ['s1'],
    })
    assert.equal(storage.getItem(sessionKey(16, 's1')), stored)

    // Once there is room again the same change is written.
    storage.quotaChars = Number.POSITIVE_INFINITY
    assert.equal(persister.save(grown).result, 'saved')
  })

  test('one session over the size cap is refused, the others are still saved', () => {
    signIn(17)
    const persister = createSessionPersister()
    const report = persister.save({
      sessions: [
        sessionWith('big', 'x'.repeat(MAX_STORED_SESSION_CHARS)),
        sessionWith('small', 'fine'),
      ],
      activeId: 'small',
    })
    assert.deepEqual(report, { result: 'failed', failedIds: ['big'] })
    assert.equal(storage.getItem(sessionKey(17, 'big')), null)
    assert.ok(storage.getItem(sessionKey(17, 'small')))
  })

  test('the total cap drops file data first, then refuses the session', () => {
    signIn(18)
    const persister = createSessionPersister()
    const filler = Array.from({ length: 4 }, (_, index) =>
      sessionWith(
        `f${index}`,
        'x'.repeat(MAX_STORED_SESSIONS_TOTAL_CHARS / 4 - 50_000)
      )
    )
    assert.equal(
      persister.save({ sessions: filler, activeId: 'f0' }).result,
      'saved'
    )

    const withImage = sessionWith('img', 'look', {
      messages: [
        {
          key: 'u',
          from: 'user',
          versions: [{ id: 'v', content: 'look' }],
          attachments: [
            {
              kind: 'image',
              name: 'a.png',
              mediaType: 'image/png',
              url: `data:image/png;base64,${'A'.repeat(300_000)}`,
            },
          ],
        },
      ],
    })
    assert.equal(
      persister.save({ sessions: [...filler, withImage], activeId: 'img' })
        .result,
      'saved-without-files'
    )
    assert.ok(!storage.getItem(sessionKey(18, 'img'))?.includes('base64'))

    const tooLong = sessionWith('img', 'y'.repeat(300_000))
    assert.deepEqual(
      persister.save({ sessions: [...filler, tooLong], activeId: 'img' }),
      { result: 'failed', failedIds: ['img'] }
    )
    assert.ok(storage.getItem(sessionKey(18, 'img'))?.includes('look'))
  })
})
