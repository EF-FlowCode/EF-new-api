import assert from 'node:assert/strict'
import { test } from 'node:test'
import { formatChartTime } from '@/lib/time'
import type { QuotaDataItem } from '@/features/dashboard/types'
import { processChartData, processUserChartData } from './charts'

// 跨年的 8 个日桶，按 MM-DD 字符串排序会把 01-0x 排到 12-2x 前面。
const DAY = 86400
const start = Date.UTC(2025, 11, 27, 12) / 1000
const timestamps = Array.from({ length: 8 }, (_, i) => start + i * DAY)
// 故意打乱输入顺序。
const data: QuotaDataItem[] = [...timestamps].reverse().map((created_at) => ({
  created_at,
  model_name: 'gpt-test',
  username: 'alice',
  count: 1,
  quota: 100,
  token_used: 10,
}))
const expected = timestamps.map((ts) => formatChartTime(ts, 'day'))

function uniqueTimes(values: Array<{ Time: string }>): string[] {
  return [...new Set(values.map((v) => v.Time))]
}

test('模型图表的时间点按真实时间排序，跨年不乱序', () => {
  const result = processChartData(data, 'day')
  assert.deepEqual(uniqueTimes(result.spec_line.data[0].values), expected)
  assert.deepEqual(uniqueTimes(result.spec_area.data[0].values), expected)
  assert.deepEqual(uniqueTimes(result.spec_model_line.data[0].values), expected)
})

test('用户趋势图的时间点按真实时间排序，跨年不乱序', () => {
  const result = processUserChartData(data, 'day')
  assert.deepEqual(uniqueTimes(result.spec_user_trend.data[0].values), expected)
})
