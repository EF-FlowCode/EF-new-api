import { getCurrencyDisplay } from './currency'
import { formatNumber, formatQuota, quotaUnitsToDollars } from './format'

// eflow: 统计卡的数字。达到一百万就缩写，完整值留给悬停 / 点按查看，
// 这样十位数也不会撑出格子。

export type StatValue = {
  /** 卡片上显示的短文本 */
  text: string
  /** 被缩写时的完整值；没有缩写则不带 */
  full?: string
}

const COMPACT_FROM = 1_000_000

function compact(value: number, locale?: string): string {
  return new Intl.NumberFormat(locale, {
    notation: 'compact',
    maximumFractionDigits: 2,
  }).format(value)
}

export function numberStat(
  value: number | null | undefined,
  locale?: string
): StatValue {
  if (value == null || !Number.isFinite(value)) return { text: '—' }
  const full = formatNumber(value)
  if (Math.abs(value) < COMPACT_FROM) return { text: full }
  return { text: compact(value, locale), full }
}

/** 额度（quota 单位）按站点货币设置显示。 */
export function quotaStat(
  quota: number | null | undefined,
  locale?: string
): StatValue {
  if (quota == null || !Number.isFinite(quota)) return { text: '—' }
  const { meta } = getCurrencyDisplay()
  const amount = quotaUnitsToDollars(quota)
  if (meta.kind === 'tokens') return numberStat(amount, locale)
  const full = formatQuota(quota)
  if (Math.abs(amount) < COMPACT_FROM) return { text: full }
  const sign = amount < 0 ? '-' : ''
  return {
    text: `${sign}${meta.symbol}${compact(Math.abs(amount), locale)}`,
    full,
  }
}
