import { formatCurrencyFromUSD, formatQuotaWithCurrency } from '@/lib/currency'
import { numberStat, type StatValue } from '@/lib/stat-value'
import type { TopupRecord } from './types'

/**
 * 订单对应的充值额度，按站点货币设置显示，与余额同一口径。
 * 后端规则（model/topup.go）：Creem 订单的 amount 已是额度，其余渠道是充值数量（1 = 1 美元额度）。
 */
export function formatTopupQuota(
  record: Pick<TopupRecord, 'amount' | 'payment_method' | 'payment_provider'>
): string {
  const options = { abbreviate: false }
  const provider = record.payment_provider || record.payment_method
  return provider === 'creem'
    ? formatQuotaWithCurrency(record.amount, options)
    : formatCurrencyFromUSD(record.amount, options)
}

/** 订单支付金额（人民币），固定两位小数、带千分位 */
export function formatPaymentAmount(money: number | null | undefined): string {
  return new Intl.NumberFormat(undefined, {
    style: 'currency',
    currency: 'CNY',
    currencyDisplay: 'narrowSymbol',
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  }).format(money ?? 0)
}

/** 统计卡里的支付金额：达到一百万缩写，悬停或点按看完整值 */
export function paymentStat(money: number, locale?: string): StatValue {
  const full = formatPaymentAmount(money)
  const short = numberStat(money, locale)
  return short.full ? { text: `¥${short.text}`, full } : { text: full }
}

/**
 * 输入即搜时订单号还没输完，后端默认按完整订单号匹配会一直搜不到，所以自动按开头匹配。
 * 用户自己写了 % 通配符、或只有 1 个字（后端要求模糊搜索至少 2 个字）时原样发送。
 */
export function toTradeNoKeyword(keyword: string): string {
  const value = keyword.trim()
  return value.length < 2 || value.includes('%') ? value : `${value}%`
}

/** 「用户 ID」输入（2433 或 #2433）→ 数字；空串返回 undefined，不合法返回 null */
export function parseUserIdInput(value: string): number | undefined | null {
  const raw = value.trim()
  if (!raw) return undefined
  if (!/^#?\d+$/.test(raw)) return null
  const id = Number(raw.replace('#', ''))
  return Number.isSafeInteger(id) && id > 0 ? id : null
}
