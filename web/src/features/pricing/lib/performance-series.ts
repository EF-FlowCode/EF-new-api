import type { PerformanceGroup } from '@/features/performance-metrics/types'
import type { UptimeDayPoint } from './mock-stats'

// A time bucket can contain failures in several groups. Count the bucket once.
export function toUptimeSeries(
  groups: Pick<PerformanceGroup, 'series'>[]
): UptimeDayPoint[] {
  const byTs = new Map<number, number[]>()
  for (const group of groups) {
    for (const { ts, success_rate: rate } of group.series) {
      if (!Number.isFinite(rate) || rate < 0 || rate > 100) continue
      const rates = byTs.get(ts) ?? []
      rates.push(rate)
      byTs.set(ts, rates)
    }
  }
  return Array.from(byTs.entries())
    .sort(([a], [b]) => a - b)
    .map(([ts, rates]) => ({
      date: new Date(ts * 1000).toISOString(),
      uptime_pct: rates.reduce((sum, rate) => sum + rate, 0) / rates.length,
      incidents: rates.some((rate) => rate < 100) ? 1 : 0,
      outage_minutes: 0,
    }))
}

export function uptimeAxisMin(series: UptimeDayPoint[]): number {
  const lowest = series.reduce(
    (min, point) => Math.min(min, point.uptime_pct),
    100
  )
  return Math.max(0, Math.min(95, Math.floor(lowest - 1)))
}
