import type { ModelPerformancePoint, MonitoringModelsResult } from '../types'

export type RateLevel =
  | 'healthy'
  | 'mild'
  | 'partial'
  | 'severe'
  | 'outage'
  | 'none'

/** eflow: 成功率 / 可用率分级，监控和排行榜的颜色与状态文字都只看这一份阈值。 */
export function rateLevel(rate: number | null | undefined): RateLevel {
  if (rate == null || !Number.isFinite(rate) || rate < 0) return 'none'
  if (rate >= 99) return 'healthy'
  if (rate >= 95) return 'mild'
  if (rate >= 80) return 'partial'
  if (rate >= 50) return 'severe'
  return 'outage'
}

// --monitoring-* 定义在 styles/index.css 的 .monitoring-dashboard 下；
// 弹层挂在 body 上，要自己带这个 class 才取得到。
const LEVEL_COLOR: Record<RateLevel, string> = {
  healthy: 'var(--monitoring-healthy)',
  mild: 'var(--monitoring-mild)',
  partial: 'var(--monitoring-warning)',
  severe: 'var(--monitoring-severe)',
  outage: 'var(--monitoring-outage)',
  none: 'var(--muted)',
}

export const RATE_LEVEL_LABEL_KEY: Record<RateLevel, string> = {
  healthy: 'Healthy',
  mild: 'Mild jitter',
  partial: 'Partial issues',
  severe: 'Severe issues',
  outage: 'Outage',
  none: 'No data',
}

/** 色块颜色 */
export function levelColor(level: RateLevel): string {
  return LEVEL_COLOR[level]
}

/** 文字颜色：混入前景色，浅色主题下黄、绿文字也看得清 */
export function levelTextColor(level: RateLevel): string {
  return level === 'none'
    ? 'var(--muted-foreground)'
    : `color-mix(in srgb, ${LEVEL_COLOR[level]} 60%, var(--foreground))`
}

export function performanceColor(rate: number | null | undefined): string {
  return levelColor(rateLevel(rate))
}

export function performanceTextColor(rate: number | null | undefined): string {
  return levelTextColor(rateLevel(rate))
}

export function formatMetricTime(ms: number | null | undefined): string {
  if (ms == null || !Number.isFinite(ms) || ms <= 0) return '—'
  return `${(ms / 1000).toFixed(2)}s`
}

export function formatMetricTps(tps: number): string {
  return Number.isFinite(tps) && tps > 0 ? `${tps.toFixed(1)} t/s` : '—'
}

export function formatCacheHitRate(rate: number | null | undefined): string {
  return rate != null && Number.isFinite(rate) && rate >= 0
    ? `${rate.toFixed(1)}%`
    : '—'
}

// Preserve holes and the common server window; never slide old data to "now".
export function modelTimelineSlots(
  series: ModelPerformancePoint[],
  window: Pick<
    MonitoringModelsResult,
    'start_time' | 'end_time' | 'bucket_seconds'
  >
) {
  const { start_time: start, end_time: end, bucket_seconds: step } = window
  if (
    !Number.isFinite(start) ||
    !Number.isFinite(end) ||
    !Number.isFinite(step) ||
    step <= 0 ||
    end < start
  )
    return []
  const first = Math.floor(start / step) * step
  const count = Math.floor((end - first) / step) + 1
  if (count > 100) return []
  const points = new Map(series.map((point) => [point.ts, point]))
  return Array.from({ length: count }, (_, index) => {
    const ts = first + index * step
    return { ts, end: Math.min(ts + step, end), point: points.get(ts) }
  })
}
