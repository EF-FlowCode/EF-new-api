import assert from 'node:assert/strict'
import { test } from 'node:test'
import { formatPeriod, formatTrend, rankHistory } from './lib.ts'

const seconds = (iso: string) => Date.parse(iso) / 1000

test('period uses Beijing dates and shows the year only when it spans years', () => {
  // 北京时间 12-15 00:30
  const start = seconds('2026-12-14T16:30:00Z')
  const end = seconds('2026-12-22T01:00:00Z')
  assert.equal(formatPeriod(start, end), '12-15 – 12-22')
  assert.equal(
    formatPeriod(seconds('2025-12-22T01:00:00Z'), end),
    '2025-12-22 – 2026-12-22'
  )
})

test('rank history is grouped by model and ordered by time', () => {
  const history = rankHistory([
    { time: 2, model_name: 'a', rank: 1 },
    { time: 1, model_name: 'a', rank: 3 },
    { time: 1, model_name: 'b', rank: 1 },
  ])
  assert.deepEqual(
    [...history],
    [
      ['a', [3, 1]],
      ['b', [1]],
    ]
  )
})

test('very large growth is shown as a multiple', () => {
  assert.deepEqual(formatTrend(28722), { label: '↑288×', up: true })
  assert.deepEqual(formatTrend(-33), { label: '↓33.0%', up: false })
})
