import assert from 'node:assert/strict'
import { test } from 'node:test'
import type { ApiKey } from '../types'
import {
  getApiKeyFormDefaultValues,
  transformApiKeyToFormDefaults,
  transformFormDataToPayload,
} from './api-key-form'

test('balance queries are opt-in and can be revoked on individual keys', () => {
  const defaults = getApiKeyFormDefaultValues(false)
  assert.equal(
    transformFormDataToPayload(defaults).allow_user_quota_query,
    false
  )
  const stored = { name: 'test', unlimited_quota: true } as ApiKey
  assert.equal(
    transformApiKeyToFormDefaults(stored).allow_user_quota_query,
    false
  )
  const enabled = transformApiKeyToFormDefaults({
    ...stored,
    allow_user_quota_query: true,
  })
  assert.equal(transformFormDataToPayload(enabled).allow_user_quota_query, true)
  enabled.allow_user_quota_query = false
  assert.equal(
    transformFormDataToPayload(enabled).allow_user_quota_query,
    false
  )
})
