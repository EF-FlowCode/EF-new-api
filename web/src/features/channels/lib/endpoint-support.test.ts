import assert from 'node:assert/strict'
import { describe, test } from 'node:test'
import {
  getAdvancedCustomConverterUpstreamPath,
  getAdvancedCustomEndpointType,
} from './advanced-custom'
import {
  getChannelEndpointSupport,
  isGovernedEndpoint,
  nonGovernedEndpoints,
} from './endpoint-support'

/** A Custom channel's routing table of proxy routes (default as the editor sets it). */
function routes(...incoming: string[]): string {
  const relay = incoming.some((path) => path !== '/v1/models')
  return JSON.stringify({
    default: relay ? 'reject' : 'adapter',
    routes: incoming.map((path) => ({
      incoming_path: path,
      upstream_path: path,
      converter: 'none',
      mode: 'proxy',
    })),
  })
}

describe('channel endpoint support', () => {
  test('derives restricted ordinary types from the capability table', () => {
    assert.deepEqual(getChannelEndpointSupport(14, ''), {
      source: 'type',
      endpoints: ['openai', 'anthropic'],
    })
    assert.deepEqual(getChannelEndpointSupport(1, ''), {
      source: 'type',
      endpoints: null,
    })
  })

  test('derives Custom endpoints from relay routes only', () => {
    assert.deepEqual(
      getChannelEndpointSupport(
        8,
        routes('/v1/chat/completions', '/v1/responses', '/v1/models')
      ),
      { source: 'routes', endpoints: ['openai', 'openai-response'] }
    )
    assert.deepEqual(getChannelEndpointSupport(8, routes('/v1/models')), {
      source: 'legacy-custom',
      endpoints: null,
    })
    // A retired advanced_custom no longer restricts the channel.
    assert.deepEqual(
      getChannelEndpointSupport(
        8,
        JSON.stringify({
          advanced_custom: {
            advanced_routes: [
              { incoming_path: '/v1/responses', upstream_path: '/r' },
            ],
          },
        })
      ),
      { source: 'legacy-custom', endpoints: null }
    )
    assert.equal(getChannelEndpointSupport(62, '').source, 'preset')
  })

  test('maps incoming paths and converter upstream defaults', () => {
    assert.equal(
      getAdvancedCustomEndpointType('/v1beta/models/{model}:generateContent'),
      'gemini'
    )
    assert.equal(getAdvancedCustomEndpointType('/v1/completions'), null)
    assert.equal(
      getAdvancedCustomConverterUpstreamPath(
        'openai_responses_to_openai_chat_completions',
        '/v1/responses'
      ),
      '/v1/chat/completions'
    )
    assert.equal(
      getAdvancedCustomConverterUpstreamPath(
        'openai_responses_to_claude_messages',
        '/v1/responses'
      ),
      '/v1/messages'
    )
    assert.equal(
      getAdvancedCustomConverterUpstreamPath('none', '/v1/messages'),
      '/v1/messages'
    )
  })
})

describe('governed endpoints on OpenAI / Anthropic channels', () => {
  test('only the three conversation endpoints of 1 / 14 are governed', () => {
    assert.equal(isGovernedEndpoint(1, 'openai-response'), true)
    assert.equal(isGovernedEndpoint(1, 'openai-response-compact'), false)
    assert.equal(isGovernedEndpoint(33, 'openai'), false)
    assert.deepEqual(nonGovernedEndpoints(14, ['openai', 'anthropic']), [])
    assert.equal(nonGovernedEndpoints(1, null), null)
    assert.deepEqual(nonGovernedEndpoints(33, ['openai', 'anthropic']), [
      'openai',
      'anthropic',
    ])
  })
})
