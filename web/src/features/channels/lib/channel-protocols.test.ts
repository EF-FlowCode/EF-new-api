import assert from 'node:assert/strict'
import { describe, test } from 'node:test'
import {
  supportsProtocolRouting,
  UPSTREAM_PROTOCOL_PATHS,
  UPSTREAM_PROTOCOLS,
} from './channel-protocols'

describe('channel protocols', () => {
  test('governed protocols and their paths match the backend', () => {
    assert.deepEqual(UPSTREAM_PROTOCOLS, ['messages', 'chat', 'responses'])
    assert.equal(UPSTREAM_PROTOCOL_PATHS.chat, '/v1/chat/completions')
    assert.equal(supportsProtocolRouting(1), true)
    assert.equal(supportsProtocolRouting(14), true)
    assert.equal(supportsProtocolRouting(8), false)
  })
})
