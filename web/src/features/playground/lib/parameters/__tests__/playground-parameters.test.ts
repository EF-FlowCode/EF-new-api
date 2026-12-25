import assert from 'node:assert/strict'
import { describe, test } from 'node:test'
import { DEFAULT_CONFIG, DEFAULT_PARAMETER_ENABLED } from '../../../constants'
import { buildChatCompletionPayload } from '../../streaming/payload-builder'
import { normalizeParameterNumberValue } from '../playground-parameters'

describe('playground parameter defaults', () => {
  test('no sampling parameter is sent until the user enables it', () => {
    const payload = buildChatCompletionPayload(
      [{ key: 'u', from: 'user', versions: [{ id: 'v', content: 'hi' }] }],
      DEFAULT_CONFIG,
      DEFAULT_PARAMETER_ENABLED
    )
    for (const key of [
      'temperature',
      'top_p',
      'max_tokens',
      'frequency_penalty',
      'presence_penalty',
      'seed',
    ]) {
      assert.equal(key in payload, false, key)
    }
  })

  test('temperature can be set to 0 and is sent once enabled', () => {
    assert.equal(normalizeParameterNumberValue('temperature', 0), 0)
    assert.equal(normalizeParameterNumberValue('temperature', -1), 0)
    const payload = buildChatCompletionPayload(
      [{ key: 'u', from: 'user', versions: [{ id: 'v', content: 'hi' }] }],
      { ...DEFAULT_CONFIG, temperature: 0 },
      { ...DEFAULT_PARAMETER_ENABLED, temperature: true }
    )
    assert.equal(payload.temperature, 0)
  })
})
