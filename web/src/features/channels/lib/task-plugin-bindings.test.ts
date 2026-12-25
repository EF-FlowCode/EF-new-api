import assert from 'node:assert/strict'
import { test } from 'node:test'
import {
  bindingsForChannel,
  compareWithEmbeddedBuild,
  shortSourceHash,
  type TaskPluginBindingStatus,
} from './task-plugin-bindings'

const binding: TaskPluginBindingStatus = {
  channel_id: 7,
  key: 'doubao',
  version: '1.0.0',
  source_hash: 'abc123def456789',
  enabled: true,
  source_stored: true,
  state: 'running',
  upgrade_available: false,
}

test('picks the bindings of one channel', () => {
  const other = { ...binding, channel_id: 8 }
  assert.deepEqual(bindingsForChannel([binding, other], 7), [binding])
  assert.deepEqual(bindingsForChannel([binding], null), [])
  assert.deepEqual(bindingsForChannel(undefined, 7), [])
})

test('shortens source hashes for display', () => {
  assert.equal(shortSourceHash('abc123def456789'), 'abc123def456')
  assert.equal(shortSourceHash('sha256:abc123def4567'), 'abc123def456')
  assert.equal(shortSourceHash(undefined), '')
})

test('compares the bound source with the embedded build', () => {
  assert.equal(compareWithEmbeddedBuild(binding), 'no-builtin')
  assert.equal(
    compareWithEmbeddedBuild({
      ...binding,
      builtin_source_hash: binding.source_hash,
    }),
    'same'
  )
  assert.equal(
    compareWithEmbeddedBuild({
      ...binding,
      builtin_source_hash: 'other',
      upgrade_available: true,
    }),
    'differs'
  )
})
