import assert from 'node:assert/strict'
import { test } from 'node:test'
import { toUptimeSeries, uptimeAxisMin } from './performance-series'

function group(rates: number[]) {
  return {
    series: rates.map((success_rate, ts) => ({
      ts,
      success_rate,
      avg_ttft_ms: 0,
      avg_latency_ms: 0,
      avg_tps: 0,
    })),
  }
}

test('success axis contains the lowest sample and retains detail at high availability', () => {
  const range = (rates: number[]) =>
    uptimeAxisMin(toUptimeSeries([group(rates)]))
  assert.equal(range([100, 88.23529411764706, 100]), 87)
  assert.equal(range([0, 100]), 0)
  assert.equal(range([100, 99.98]), 95)
})

test('one period with failures in several groups counts once and missing samples are omitted', () => {
  const series = toUptimeSeries([group([100, 80, NaN]), group([100, 90, NaN])])
  assert.deepEqual(
    series.map((p) => p.uptime_pct),
    [100, 85]
  )
  assert.deepEqual(
    series.map((p) => p.incidents),
    [0, 1]
  )
})
