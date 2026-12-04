import assert from 'node:assert/strict'
import { describe, test } from 'node:test'
import {
  defaultProtocolSelection,
  describeProtocolChanges,
  normalizeProtocolSelection,
  normalizeUpstreamProtocols,
  protocolFallbackBlock,
  protocolRouteOutcome,
  protocolSelectionFromSettings,
  protocolStatesFromSelection,
  protocolStatesToSelection,
  resolveProtocolStates,
  supportsProtocolRouting,
  type ProtocolSelection,
  type ProtocolState,
} from './channel-protocols'

const native = (
  ...protocols: ('messages' | 'chat' | 'responses')[]
): ProtocolSelection => ({ native: protocols, rejected: [] })

describe('channel protocols', () => {
  test('pre-selects only protocols the probe confirmed', () => {
    assert.deepEqual(
      defaultProtocolSelection({
        probed_at: 1,
        model: 'm',
        items: [
          { protocol: 'responses', verdict: 'supported', traffic_count: 0 },
          {
            protocol: 'messages',
            verdict: 'unknown',
            reason: 'client_restricted',
            traffic_count: 9,
          },
          { protocol: 'chat', verdict: 'supported', traffic_count: 0 },
        ],
      }),
      ['chat', 'responses']
    )
    assert.deepEqual(defaultProtocolSelection(undefined), [])
  })

  test('routes undeclared protocols through Chat unless chat is off or bodies pass through', () => {
    assert.equal(
      protocolRouteOutcome('messages', native('messages', 'chat'), false),
      'native'
    )
    assert.equal(
      protocolRouteOutcome('responses', native('messages', 'chat'), false),
      'chat_fallback'
    )
    assert.equal(
      protocolRouteOutcome('responses', native('messages', 'chat'), true),
      'rejected'
    )
    assert.equal(
      protocolRouteOutcome('chat', native('messages'), false),
      'rejected'
    )
  })

  test('rejected protocols are never served, even when a fallback exists', () => {
    const selection = { native: ['chat'], rejected: ['responses'] } as const
    assert.equal(
      protocolRouteOutcome('responses', selection, false),
      'rejected'
    )
    assert.equal(
      protocolRouteOutcome('messages', selection, false),
      'chat_fallback'
    )
    assert.equal(
      protocolRouteOutcome(
        'chat',
        { native: ['messages'], rejected: ['chat'] },
        false,
        14
      ),
      'rejected'
    )
  })

  test('Anthropic channels without chat convert Chat requests to Messages', () => {
    assert.equal(
      protocolRouteOutcome('chat', native('messages'), false, 14),
      'messages_fallback'
    )
    assert.equal(
      protocolRouteOutcome('responses', native('messages'), false, 14),
      'rejected'
    )
    assert.equal(
      protocolRouteOutcome('chat', native('messages'), true, 14),
      'rejected'
    )
    assert.equal(
      protocolRouteOutcome('chat', native('messages'), false, 1),
      'rejected'
    )
  })

  test('describes per-protocol changes against the saved selection', () => {
    assert.deepEqual(
      describeProtocolChanges(native(), native('messages', 'chat'), false),
      [
        { protocol: 'messages', before: 'legacy', after: 'native' },
        { protocol: 'chat', before: 'legacy', after: 'native' },
        { protocol: 'responses', before: 'legacy', after: 'chat_fallback' },
      ]
    )
    assert.deepEqual(
      describeProtocolChanges(
        native('messages', 'chat', 'responses'),
        native('messages', 'chat'),
        false
      ),
      [{ protocol: 'responses', before: 'native', after: 'chat_fallback' }]
    )
    assert.deepEqual(
      describeProtocolChanges(
        native('messages', 'chat'),
        { native: ['messages', 'chat'], rejected: ['responses'] },
        false
      ),
      [{ protocol: 'responses', before: 'chat_fallback', after: 'rejected' }]
    )
  })

  test('normalizes order and scope', () => {
    assert.deepEqual(
      normalizeUpstreamProtocols(['responses', 'chat', 'x', 'chat']),
      ['chat', 'responses']
    )
    assert.equal(supportsProtocolRouting(1), true)
    assert.equal(supportsProtocolRouting(8), false)
  })

  test('normalizes rejections like the backend', () => {
    assert.deepEqual(
      normalizeProtocolSelection(['chat'], ['chat', 'responses', 'x']),
      { native: ['chat'], rejected: ['responses'] }
    )
    // Without a native protocol the channel is undeclared: nothing is rejected.
    assert.deepEqual(normalizeProtocolSelection([], ['messages']), {
      native: [],
      rejected: [],
    })
    assert.deepEqual(
      protocolSelectionFromSettings({
        upstream_protocols: ['messages'],
        rejected_protocols: ['responses'],
      }),
      { native: ['messages'], rejected: ['responses'] }
    )
  })
})

describe('three-state protocol editing', () => {
  const states = (
    messages: ProtocolState,
    chat: ProtocolState,
    responses: ProtocolState
  ) => ({ messages, chat, responses })

  test('loads stored selections as native / fallback / reject', () => {
    assert.deepEqual(
      protocolStatesFromSelection({
        native: ['chat'],
        rejected: ['responses'],
      }),
      states('fallback', 'native', 'reject')
    )
    assert.deepEqual(
      protocolStatesFromSelection(native()),
      states('fallback', 'fallback', 'fallback')
    )
  })

  test('fallback availability follows chat, pass-through and channel type', () => {
    const s = states('fallback', 'native', 'fallback')
    assert.equal(protocolFallbackBlock('messages', s, false, 1), null)
    assert.equal(protocolFallbackBlock('messages', s, true, 1), 'pass_through')
    assert.equal(
      protocolFallbackBlock(
        'responses',
        states('native', 'reject', 'fallback'),
        false,
        1
      ),
      'chat_not_native'
    )
    // Chat itself has no "to Chat" state; Anthropic converts it to Messages.
    assert.equal(protocolFallbackBlock('chat', s, false, 1), 'not_applicable')
    assert.equal(
      protocolFallbackBlock(
        'chat',
        states('native', 'fallback', 'reject'),
        false,
        14
      ),
      null
    )
    assert.equal(
      protocolFallbackBlock(
        'chat',
        states('reject', 'fallback', 'reject'),
        false,
        14
      ),
      'messages_not_native'
    )
  })

  test('an unavailable fallback resolves to reject and is saved as such', () => {
    const s = states('fallback', 'native', 'fallback')
    assert.deepEqual(
      resolveProtocolStates(s, true, 1),
      states('reject', 'native', 'reject')
    )
    assert.deepEqual(protocolStatesToSelection(s, false, 1), {
      native: ['chat'],
      rejected: [],
    })
    assert.deepEqual(protocolStatesToSelection(s, true, 1), {
      native: ['chat'],
      rejected: ['messages', 'responses'],
    })
    // OpenAI chat without native chat is effectively not served.
    assert.deepEqual(
      protocolStatesToSelection(
        states('native', 'fallback', 'reject'),
        false,
        1
      ),
      { native: ['messages'], rejected: ['chat', 'responses'] }
    )
    // Anthropic Messages-only keeps the adaptor conversion for chat.
    assert.deepEqual(
      protocolStatesToSelection(
        states('native', 'fallback', 'reject'),
        false,
        14
      ),
      { native: ['messages'], rejected: ['responses'] }
    )
  })

  test('no native protocol saves an undeclared channel', () => {
    assert.deepEqual(
      protocolStatesToSelection(
        states('reject', 'reject', 'fallback'),
        false,
        1
      ),
      { native: [], rejected: [] }
    )
  })

  test('saving the loaded states of existing data changes no routing', () => {
    for (const [type, stored] of [
      [1, native('messages', 'chat')],
      [1, native('messages', 'responses')],
      [14, native('messages')],
      [14, native('messages', 'chat', 'responses')],
    ] as const) {
      for (const passThrough of [false, true]) {
        const next = protocolStatesToSelection(
          protocolStatesFromSelection(stored),
          passThrough,
          type
        )
        assert.deepEqual(
          describeProtocolChanges(stored, next, passThrough, type),
          []
        )
      }
    }
  })
})
