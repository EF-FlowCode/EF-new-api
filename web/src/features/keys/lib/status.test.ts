import assert from 'node:assert/strict'
import { describe, test } from 'node:test'
import { API_KEY_STATUS } from '../constants'
import { getApiKeyStatus } from './status'

const NOW = 1_800_000_000
const key = {
  status: API_KEY_STATUS.ENABLED as number,
  expired_time: -1,
  remain_quota: 10,
  unlimited_quota: false,
}

// 与 controller/token_test.go 的 TestTokenListStatusFilterMySQL 保持同一口径
describe('effective api key status', () => {
  test('keeps a usable key enabled', () => {
    assert.equal(getApiKeyStatus(key, NOW), API_KEY_STATUS.ENABLED)
    assert.equal(
      getApiKeyStatus({ ...key, expired_time: NOW }, NOW),
      API_KEY_STATUS.ENABLED
    )
    assert.equal(
      getApiKeyStatus({ ...key, remain_quota: 0, unlimited_quota: true }, NOW),
      API_KEY_STATUS.ENABLED
    )
  })

  test('reports expiry before exhaustion when status is stale', () => {
    assert.equal(
      getApiKeyStatus({ ...key, expired_time: NOW - 1, remain_quota: 0 }, NOW),
      API_KEY_STATUS.EXPIRED
    )
    assert.equal(
      getApiKeyStatus({ ...key, remain_quota: -5 }, NOW),
      API_KEY_STATUS.EXHAUSTED
    )
  })

  test('keeps a stored non-enabled status', () => {
    for (const status of [
      API_KEY_STATUS.DISABLED,
      API_KEY_STATUS.EXPIRED,
      API_KEY_STATUS.EXHAUSTED,
    ]) {
      assert.equal(
        getApiKeyStatus({ ...key, status, expired_time: NOW - 1 }, NOW),
        status
      )
    }
  })
})
