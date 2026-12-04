import assert from 'node:assert/strict'
import { test } from 'node:test'
import { calculateDashboardStats } from './stats'

test('缓存读取 / 写入与总 token 分开累计，缺失或异常值按 0', () => {
  const stats = calculateDashboardStats([
    {
      created_at: 3600,
      count: 2,
      quota: 100,
      token_used: 1000,
      cache_read_tokens: 600,
      cache_creation_tokens: 50,
    },
    // 升级前的历史桶没有缓存字段。
    { created_at: 7200, count: 1, quota: 10, token_used: 30 },
    {
      created_at: 10800,
      count: 1,
      cache_read_tokens: -5,
      cache_creation_tokens: Number.NaN,
    },
  ])

  assert.deepEqual(stats, {
    totalQuota: 110,
    totalCount: 4,
    totalTokens: 1030,
    totalCacheReadTokens: 600,
    totalCacheCreationTokens: 50,
  })
})
