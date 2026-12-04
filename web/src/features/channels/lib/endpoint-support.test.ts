import assert from 'node:assert/strict'
import { describe, test } from 'node:test'
import {
  getAdvancedCustomConverterUpstreamPath,
  getAdvancedCustomEndpointType,
} from './advanced-custom'
import {
  CHANNEL_FORM_DEFAULT_VALUES,
  transformFormDataToCreatePayload,
} from './channel-form'
import {
  endpointOverrideOptions,
  getChannelEndpointSupport,
  getGovernedEndpointSummary,
  isGovernedEndpoint,
  legacyGovernedOverrideBlocks,
  nonGovernedEndpoints,
  normalizeEndpointOverride,
  supportsEndpointOverride,
  visibleEndpointOverride,
} from './endpoint-support'

function routes(...incoming: string[]): string {
  return JSON.stringify({
    advanced_routes: incoming.map((path) => ({
      incoming_path: path,
      upstream_path: path,
      converter: 'none',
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
    assert.equal(getChannelEndpointSupport(62, '').source, 'preset')
  })

  test('only ordinary channels honor the manual override', () => {
    assert.equal(supportsEndpointOverride(1), true)
    assert.equal(supportsEndpointOverride(14), true)
    assert.equal(supportsEndpointOverride(8), false)
    assert.equal(supportsEndpointOverride(63), false)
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
      getAdvancedCustomConverterUpstreamPath('none', '/v1/messages'),
      '/v1/messages'
    )
  })
})

describe('manual endpoint override persistence', () => {
  const values = (type: number, endpoints = ['openai-response']) => ({
    ...CHANNEL_FORM_DEFAULT_VALUES,
    name: 'c',
    models: 'm',
    key: 'k',
    type,
    supported_endpoint_types: endpoints,
  })
  const saved = (type: number, endpoints?: string[]) =>
    JSON.parse(
      transformFormDataToCreatePayload(values(type, endpoints)).channel
        .settings || '{}'
    ).supported_endpoint_types

  test('keeps the override on ordinary channels', () => {
    assert.deepEqual(saved(3), ['openai-response'])
  })

  test('drops the ignored override on Custom channels', () => {
    assert.equal(saved(8), undefined)
  })

  test('OpenAI / Anthropic overrides only limit the other endpoints', () => {
    // Governed entries alone are no override at all.
    assert.equal(saved(1), undefined)
    assert.equal(saved(14, ['anthropic']), undefined)
    // The type's governed endpoints are kept open for the protocol states.
    assert.deepEqual(saved(1, ['embeddings', 'openai-response']), [
      'anthropic',
      'openai',
      'openai-response',
      'embeddings',
    ])
    assert.deepEqual(saved(14, ['embeddings']), [
      'anthropic',
      'openai',
      'embeddings',
    ])
  })
})

describe('governed endpoints on OpenAI / Anthropic channels', () => {
  test('override options and visible values exclude governed endpoints', () => {
    const values = (type: number) =>
      endpointOverrideOptions(type).map((option) => option.value)
    assert.equal(values(1).includes('openai'), false)
    assert.equal(values(14).includes('anthropic'), false)
    assert.equal(values(1).includes('embeddings'), true)
    assert.equal(values(3).includes('openai'), true)
    assert.deepEqual(
      visibleEndpointOverride(1, ['openai', 'embeddings', 'anthropic']),
      ['embeddings']
    )
    assert.deepEqual(visibleEndpointOverride(3, ['openai']), ['openai'])
    assert.equal(isGovernedEndpoint(1, 'openai-response'), true)
    assert.equal(isGovernedEndpoint(1, 'openai-response-compact'), false)
    assert.equal(isGovernedEndpoint(33, 'openai'), false)
    assert.deepEqual(normalizeEndpointOverride(3, ['openai', 'openai']), [
      'openai',
    ])
  })

  test('summarizes governed endpoints from the protocol states', () => {
    assert.equal(getGovernedEndpointSummary(3, {}, false), null)
    assert.deepEqual(getGovernedEndpointSummary(14, {}, false), {
      declared: false,
      endpoints: ['anthropic', 'openai'],
    })
    assert.deepEqual(
      getGovernedEndpointSummary(
        1,
        { upstream_protocols: ['chat'], rejected_protocols: ['responses'] },
        false
      ),
      {
        declared: true,
        outcomes: {
          messages: 'chat_fallback',
          chat: 'native',
          responses: 'rejected',
        },
      }
    )
    assert.deepEqual(
      getGovernedEndpointSummary(
        14,
        { upstream_protocols: ['messages'] },
        true
      ),
      {
        declared: true,
        outcomes: {
          messages: 'native',
          chat: 'rejected',
          responses: 'rejected',
        },
      }
    )
    assert.deepEqual(nonGovernedEndpoints(14, ['openai', 'anthropic']), [])
    assert.equal(nonGovernedEndpoints(1, null), null)
    assert.deepEqual(nonGovernedEndpoints(33, ['openai', 'anthropic']), [
      'openai',
      'anthropic',
    ])
  })

  test('flags a stored override that still blocks governed endpoints', () => {
    assert.deepEqual(legacyGovernedOverrideBlocks(1, ['openai-response']), [
      'anthropic',
      'openai',
    ])
    assert.deepEqual(
      legacyGovernedOverrideBlocks(14, ['anthropic', 'openai', 'embeddings']),
      []
    )
    assert.deepEqual(legacyGovernedOverrideBlocks(1, []), [])
    assert.deepEqual(legacyGovernedOverrideBlocks(1, ['unknown']), [])
    assert.deepEqual(legacyGovernedOverrideBlocks(3, ['openai']), [])
  })
})
