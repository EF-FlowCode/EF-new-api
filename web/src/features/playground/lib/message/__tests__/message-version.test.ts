import assert from 'node:assert/strict'
import { describe, test } from 'node:test'
import type { Message } from '../../../types'
import { buildChatCompletionPayload } from '../../streaming/payload-builder'
import {
  applyMessageEdit,
  createRegeneratedMessages,
  switchMessageVersionByKey,
} from '../conversation-message-utils'
import {
  applyStreamingChunk,
  completeAssistantMessage,
} from '../message-streaming-utils'
import { updateAssistantMessageWithError } from '../message-update-utils'
import { getCurrentVersion, getMessageContent } from '../message-utils'
import { canSwitchVersions } from '../message-version-utils'

const CONFIG = {
  model: 'm',
  group: 'default',
  temperature: 1,
  top_p: 1,
  max_tokens: 1,
  frequency_penalty: 0,
  presence_penalty: 0,
  seed: null,
  stream: true,
}

const PARAMETERS_OFF = {
  temperature: false,
  top_p: false,
  max_tokens: false,
  frequency_penalty: false,
  presence_penalty: false,
  seed: false,
}

function conversation(): Message[] {
  return [
    { key: 'u1', from: 'user', versions: [{ id: 'q', content: 'Question' }] },
    {
      key: 'a1',
      from: 'assistant',
      versions: [{ id: 'v1', content: 'First answer' }],
      status: 'complete',
      durationMs: 1000,
      reasoning: { content: 'First thought', duration: 1 },
    },
  ]
}

function stream(messages: Message[], text: string): Message[] {
  const last = messages.at(-1)!
  const updated = completeAssistantMessage(
    applyStreamingChunk(last, 'content', text)
  )
  return [...messages.slice(0, -1), updated]
}

describe('regenerated answer versions', () => {
  test('regenerating keeps the old answer as a version with its own state', () => {
    const regenerated = createRegeneratedMessages(conversation(), 'a1')!
    const answer = regenerated[1]

    assert.equal(answer.key, 'a1')
    assert.equal(answer.versions.length, 2)
    assert.equal(answer.activeVersion, 1)
    assert.equal(answer.status, 'loading')
    assert.equal(answer.reasoning, undefined)
    assert.equal(answer.versions[0].state?.durationMs, 1000)
    assert.equal(answer.versions[0].state?.reasoning?.content, 'First thought')

    // The old answer is not sent back as context for the new one.
    const payload = buildChatCompletionPayload(
      regenerated,
      CONFIG,
      PARAMETERS_OFF
    )
    assert.deepEqual(payload.messages, [{ role: 'user', content: 'Question' }])

    const done = stream(regenerated, 'Second answer')
    assert.equal(getMessageContent(done[1]), 'Second answer')
    assert.equal(done[1].versions[0].content, 'First answer')
    assert.ok(canSwitchVersions(done[1]))
  })

  test('switching versions restores each answer and its state', () => {
    let messages = stream(
      createRegeneratedMessages(conversation(), 'a1')!,
      'Second answer'
    )
    const secondDuration = messages[1].durationMs

    messages = switchMessageVersionByKey(messages, 'a1', 0)
    assert.equal(getMessageContent(messages[1]), 'First answer')
    assert.equal(messages[1].durationMs, 1000)
    assert.equal(messages[1].reasoning?.content, 'First thought')
    assert.equal(messages[1].versions[0].state, undefined)

    messages = switchMessageVersionByKey(messages, 'a1', 1)
    assert.equal(getMessageContent(messages[1]), 'Second answer')
    assert.equal(messages[1].durationMs, secondDuration)
    assert.equal(messages[1].reasoning, undefined)

    // Out-of-range indexes are ignored.
    assert.equal(switchMessageVersionByKey(messages, 'a1', 5)[1], messages[1])
  })

  test('the chosen version is the one sent as context afterwards', () => {
    let messages = stream(
      createRegeneratedMessages(conversation(), 'a1')!,
      'Second answer'
    )
    messages = switchMessageVersionByKey(messages, 'a1', 0)
    messages = [
      ...messages,
      {
        key: 'u2',
        from: 'user',
        versions: [{ id: 'q2', content: 'Follow-up' }],
      },
    ]

    const payload = buildChatCompletionPayload(messages, CONFIG, PARAMETERS_OFF)
    assert.deepEqual(payload.messages[1], {
      role: 'assistant',
      content: 'First answer',
    })
  })

  test('a failed regeneration is replaced instead of kept', () => {
    const failed = updateAssistantMessageWithError(
      createRegeneratedMessages(conversation(), 'a1')!,
      'boom'
    )
    assert.equal(failed[1].versions.length, 2)
    assert.equal(failed[1].status, 'error')

    const retried = createRegeneratedMessages(failed, 'a1')!
    assert.equal(retried[1].versions.length, 2)
    assert.equal(retried[1].versions[0].content, 'First answer')
    assert.equal(getCurrentVersion(retried[1]).content, '')

    // The old answer is still reachable after the failure.
    const back = switchMessageVersionByKey(failed, 'a1', 0)
    assert.equal(getMessageContent(back[1]), 'First answer')
    assert.equal(back[1].status, 'complete')
    assert.equal(back[1].errorCode, undefined)
  })

  test('regenerating from the user message adds a version to its answer', () => {
    const messages = [
      ...conversation(),
      { key: 'u2', from: 'user', versions: [{ id: 'q2', content: 'Later' }] },
    ] satisfies Message[]

    const regenerated = createRegeneratedMessages(messages, 'u1')!
    assert.deepEqual(
      regenerated.map((message) => message.key),
      ['u1', 'a1']
    )
    assert.equal(regenerated[1].versions.length, 2)
    assert.equal(regenerated[1].versions[1].parentId, 'q')
  })
})

describe('edit and resend keeps earlier answers as a branch', () => {
  function editAndResend(messages: Message[], content: string) {
    const result = applyMessageEdit(messages, 'u1', content, true)!
    assert.equal(result.shouldSend, true)
    return result.messages
  }

  test('the old question and answer stay reachable from the answer versions', () => {
    const later = {
      key: 'u2',
      from: 'user',
      versions: [{ id: 'q2', content: 'Later' }],
    } satisfies Message
    let messages = editAndResend([...conversation(), later], 'Better question')

    // Later messages are dropped, as with regenerate.
    assert.deepEqual(
      messages.map((message) => message.key),
      ['u1', 'a1']
    )
    assert.equal(getMessageContent(messages[0]), 'Better question')
    assert.equal(messages[0].versions.length, 2)
    assert.equal(messages[1].versions.length, 2)
    assert.equal(messages[1].status, 'loading')

    // Only the edited question is sent.
    const payload = buildChatCompletionPayload(messages, CONFIG, PARAMETERS_OFF)
    assert.deepEqual(payload.messages, [
      { role: 'user', content: 'Better question' },
    ])

    messages = stream(messages, 'Better answer')
    messages = switchMessageVersionByKey(messages, 'a1', 0)
    assert.equal(getMessageContent(messages[1]), 'First answer')
    assert.equal(getMessageContent(messages[0]), 'Question')
    assert.equal(messages[1].reasoning?.content, 'First thought')

    messages = switchMessageVersionByKey(messages, 'a1', 1)
    assert.equal(getMessageContent(messages[1]), 'Better answer')
    assert.equal(getMessageContent(messages[0]), 'Better question')
  })

  test('regenerated versions of the old question all stay with it', () => {
    let messages = stream(
      createRegeneratedMessages(conversation(), 'a1')!,
      'Second answer'
    )
    messages = stream(editAndResend(messages, 'Edited'), 'Edited answer')
    assert.equal(messages[1].versions.length, 3)

    for (const index of [0, 1]) {
      const shown = switchMessageVersionByKey(messages, 'a1', index)
      assert.equal(getMessageContent(shown[0]), 'Question')
    }
    assert.equal(
      getMessageContent(switchMessageVersionByKey(messages, 'a1', 2)[0]),
      'Edited'
    )
  })

  test('a failed answer is replaced together with its question', () => {
    const failed = updateAssistantMessageWithError(
      editAndResend(conversation(), 'Edited'),
      'boom'
    )
    const retried = editAndResend(failed, 'Edited again')

    // The failed branch is gone; the original branch is kept.
    assert.deepEqual(
      retried[0].versions.map((version) => version.content),
      ['Question', 'Edited again']
    )
    assert.equal(retried[1].versions.length, 2)
    assert.equal(
      getMessageContent(switchMessageVersionByKey(retried, 'a1', 0)[0]),
      'Question'
    )
  })

  test('without an answer the question is simply replaced', () => {
    const messages = editAndResend(conversation().slice(0, 1), 'Edited')
    assert.deepEqual(
      messages[0].versions.map((version) => version.content),
      ['Edited']
    )
    assert.equal(messages[1].versions[0].parentId, messages[0].versions[0].id)
  })

  test('a plain save edits the shown version in place', () => {
    const result = applyMessageEdit(conversation(), 'u1', 'Typo fixed', false)!
    assert.equal(result.shouldSend, false)
    assert.equal(result.messages.length, 2)
    assert.deepEqual(result.messages[0].versions, [
      { id: 'q', content: 'Typo fixed' },
    ])
  })
})
