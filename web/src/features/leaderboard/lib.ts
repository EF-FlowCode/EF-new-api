import type { ModelRankingRankPoint } from './types'

// eflow: 平台「今天」按北京时间切桶，区间日期统一用东八区，不随浏览器时区漂移。
function beijingDate(unixSeconds: number): string {
  return new Date((unixSeconds + 8 * 3600) * 1000).toISOString().slice(0, 10)
}

/** 日期区间：同一年只写月日，跨年写全，避免「12-20 – 12-20」这种看不出一年的写法。 */
export function formatPeriod(start: number, end: number): string {
  const from = beijingDate(start)
  const to = beijingDate(end)
  return from.slice(0, 4) === to.slice(0, 4)
    ? `${from.slice(5)} – ${to.slice(5)}`
    : `${from} – ${to}`
}

/** 每个模型按时间升序的名次 */
export function rankHistory(
  points: readonly ModelRankingRankPoint[]
): Map<string, number[]> {
  const result = new Map<string, number[]>()
  for (const point of [...points].sort((a, b) => a.time - b.time)) {
    const ranks = result.get(point.model_name)
    if (ranks) ranks.push(point.rank)
    else result.set(point.model_name, [point.rank])
  }
  return result
}

// Trend percentage -> short signed label, e.g. "↑159%" / "↓33.0%".
export function formatTrend(pct: number): { label: string; up: boolean } {
  const up = pct >= 0
  const abs = Math.abs(pct)
  // eflow: 涨幅极大时（短周期 / 小基数常见，原始数据会出现 ↑28722% 这种天文数字）
  // 改用「倍数」表达，更易读也更诚实：cur/prev = 1 + pct/100，例 28722% → ↑288×。
  // 下跌恒在 0~100% 区间，仍用百分比。
  if (up && abs >= 1000) {
    const x = Math.round(1 + abs / 100)
    return { label: `↑${x}×`, up }
  }
  // Large ratios as integers, small ones keep one decimal (mirrors the mock).
  const num = abs >= 100 ? Math.round(abs).toString() : abs.toFixed(1)
  return { label: `${up ? '↑' : '↓'}${num}%`, up }
}
