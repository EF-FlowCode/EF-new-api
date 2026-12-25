import assert from 'node:assert/strict'
import { describe, test } from 'node:test'
import { DEFAULT_SESSION_TITLE, MAX_SESSIONS } from '../../../constants'
import type { Message } from '../../../types'
import {
  appendUserMessagePair,
  createRegeneratedMessages,
  removeMessageByKey,
  switchMessageVersionByKey,
} from '../../message/conversation-message-utils'
import {
  applyStreamingChunk,
  completeAssistantMessage,
} from '../../message/message-streaming-utils'
import { buildChatCompletionPayload } from '../../streaming/payload-builder'
import {
  addSession,
  addSessionWithLimit,
  createSessionStore,
  deriveSessionTitle,
  getActiveSession,
  removeSession,
  renameSession,
  sessionMatchesQuery,
  setActiveSystemPrompt,
  switchSession,
  updateActiveSessionMessages,
} from '../session-utils'
import { estimateConversationUsage, trimConversation } from '../token-estimate'

function userMessage(key: string, content: string): Message {
  return { key, from: 'user', versions: [{ id: `${key}-v`, content }] }
}

describe('playground sessions', () => {
  test('derives the title from the first user message until renamed', () => {
    let store = createSessionStore()
    assert.equal(getActiveSession(store)?.title, DEFAULT_SESSION_TITLE)

    store = updateActiveSessionMessages(store, [
      userMessage('u1', '  Explain   blue-green\ndeploys  '),
    ])
    assert.equal(getActiveSession(store)?.title, 'Explain blue-green deploys')

    store = renameSession(store, store.activeId, 'Deploy notes')
    store = updateActiveSessionMessages(store, [userMessage('u2', 'Other')])
    assert.equal(getActiveSession(store)?.title, 'Deploy notes')
    assert.equal(
      deriveSessionTitle([userMessage('x', 'a'.repeat(40))]).length,
      31
    )
  })

  test('reuses an empty session and keeps at least one session', () => {
    const empty = createSessionStore()
    assert.equal(addSession(empty), empty)

    const withMessages = updateActiveSessionMessages(empty, [
      userMessage('u1', 'hi'),
    ])
    const two = addSession(withMessages)
    assert.equal(two.sessions.length, 2)
    assert.notEqual(two.activeId, withMessages.activeId)
    assert.equal(
      switchSession(two, withMessages.activeId).activeId,
      withMessages.activeId
    )
    assert.equal(switchSession(two, 'missing'), two)

    const one = removeSession(two, two.activeId)
    assert.equal(one.sessions.length, 1)
    assert.equal(one.activeId, withMessages.activeId)
    const fresh = removeSession(one, one.activeId)
    assert.equal(fresh.sessions.length, 1)
    assert.deepEqual(fresh.sessions[0].messages, [])
  })

  test('search matches titles and message text case-insensitively', () => {
    const store = updateActiveSessionMessages(createSessionStore(), [
      userMessage('u1', 'Hello Rolling Deploy'),
    ])
    const session = getActiveSession(store)!
    assert.ok(sessionMatchesQuery(session, 'rolling'))
    assert.ok(sessionMatchesQuery(session, ''))
    assert.ok(!sessionMatchesQuery(session, 'mysql'))
  })

  test('a new session over the limit removes only the least recently updated one', () => {
    const sessions = Array.from({ length: MAX_SESSIONS }, (_, index) => ({
      id: `s${index}`,
      title: `Chat ${index}`,
      createdAt: index,
      updatedAt: 1000 + index,
      messages: [userMessage(`u${index}`, 'hi')],
    }))
    const full = { sessions, activeId: 's0' }

    const { store, evicted } = addSessionWithLimit(full)
    assert.equal(store.sessions.length, MAX_SESSIONS)
    assert.equal(evicted?.id, 's0')
    assert.ok(!store.sessions.some((session) => session.id === 's0'))
    assert.equal(getActiveSession(store)?.messages.length, 0)

    // Below the limit nothing is removed; an empty active session is reused.
    const roomy = { sessions: sessions.slice(0, 3), activeId: 's1' }
    assert.equal(addSessionWithLimit(roomy).evicted, null)
    assert.equal(addSessionWithLimit(roomy).store.sessions.length, 4)
    const reused = addSessionWithLimit(store)
    assert.equal(reused.store, store)
    assert.equal(reused.evicted, null)

    // Over the limit (history kept from before the limit): still one at a time.
    const overfull = {
      sessions: [
        ...sessions,
        ...sessions.map((session) => ({
          ...session,
          id: `x${session.id}`,
          updatedAt: session.updatedAt + 5000,
        })),
      ],
      activeId: 'xs0',
    }
    const trimmed = addSessionWithLimit(overfull)
    assert.equal(trimmed.store.sessions.length, overfull.sessions.length)
    assert.equal(trimmed.evicted?.id, 's0')
  })
})

describe('sidebar order (updatedAt)', () => {
  function answered(): Message[] {
    return [
      userMessage('u1', 'Question'),
      {
        key: 'a1',
        from: 'assistant',
        status: 'complete',
        versions: [
          { id: 'v1', content: 'First' },
          { id: 'v2', content: 'Second' },
        ],
      },
    ]
  }

  function storeAt(messages: Message[], updatedAt: number) {
    const store = createSessionStore(messages)
    return {
      ...store,
      sessions: store.sessions.map((session) => ({ ...session, updatedAt })),
    }
  }

  const updatedAt = (store: ReturnType<typeof storeAt>) =>
    getActiveSession(store)!.updatedAt

  test('browsing and tidying do not move a session to the top', () => {
    const store = storeAt(answered(), 100)

    const switched = updateActiveSessionMessages(
      store,
      switchMessageVersionByKey(answered(), 'a1', 0),
      999
    )
    assert.equal(updatedAt(switched), 100)

    const deleted = updateActiveSessionMessages(
      store,
      removeMessageByKey(answered(), 'a1'),
      999
    )
    assert.equal(updatedAt(deleted), 100)

    assert.equal(updatedAt(updateActiveSessionMessages(store, [], 999)), 100)
    assert.equal(updatedAt(setActiveSystemPrompt(store, 'Be brief')), 100)
    assert.equal(updatedAt(renameSession(store, store.activeId, 'Notes')), 100)
  })

  test('sending, regenerating and finishing an answer do', () => {
    const store = storeAt(answered(), 100)

    const sent = appendUserMessagePair(answered(), 'Next')
    assert.equal(updatedAt(updateActiveSessionMessages(store, sent, 200)), 200)

    const regenerated = createRegeneratedMessages(answered(), 'a1')!
    assert.equal(
      updatedAt(updateActiveSessionMessages(store, regenerated, 300)),
      300
    )

    const running = storeAt(regenerated, 300)
    const streaming = regenerated.map((message) =>
      message.key === 'a1'
        ? applyStreamingChunk(message, 'content', 'partial')
        : message
    )
    const midStream = updateActiveSessionMessages(running, streaming, 350)
    assert.equal(updatedAt(midStream), 300)

    const done = streaming.map((message) =>
      message.key === 'a1' ? completeAssistantMessage(message) : message
    )
    assert.equal(
      updatedAt(updateActiveSessionMessages(midStream, done, 400)),
      400
    )
  })
})

describe('system prompt and context usage', () => {
  test('injects the session system prompt as the first message once', () => {
    const store = setActiveSystemPrompt(createSessionStore(), ' Be brief ')
    const payload = buildChatCompletionPayload(
      [userMessage('u1', 'hi')],
      {
        model: 'm',
        group: 'default',
        temperature: 1,
        top_p: 1,
        max_tokens: 1,
        frequency_penalty: 0,
        presence_penalty: 0,
        seed: null,
        stream: true,
      },
      {
        temperature: false,
        top_p: false,
        max_tokens: false,
        frequency_penalty: false,
        presence_penalty: false,
        seed: false,
      },
      getActiveSession(store)?.systemPrompt
    )
    assert.deepEqual(payload.messages, [
      { role: 'system', content: 'Be brief' },
      { role: 'user', content: 'hi' },
    ])
  })

  test('estimates tokens including extracted file text and counts other files', () => {
    const usage = estimateConversationUsage(
      [
        {
          ...userMessage('u1', '你好'),
          attachments: [
            {
              kind: 'text',
              name: 'a.txt',
              mediaType: 'text/plain',
              text: 'abcd',
            },
            {
              kind: 'file',
              name: 'a.pdf',
              mediaType: 'application/pdf',
              url: 'data:',
            },
          ],
        },
      ],
      'abcdefgh'
    )
    // system: 2 + 4, message: 2 + 4, text attachment: 1
    assert.deepEqual(usage, { tokens: 13, messages: 1, files: 1 })
  })

  test('trimming keeps system messages and the most recent messages', () => {
    const messages: Message[] = [
      { key: 's', from: 'system', versions: [{ id: 's', content: 'sys' }] },
      ...Array.from({ length: 5 }, (_, index) =>
        userMessage(`u${index}`, `m${index}`)
      ),
    ]
    assert.deepEqual(
      trimConversation(messages, 2).map((message) => message.key),
      ['s', 'u3', 'u4']
    )
  })
})
