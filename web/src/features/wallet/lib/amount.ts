import {
  formatLocalCurrencyAmount,
  formatQuotaWithCurrency,
  getCurrencyDisplay,
} from '@/lib/currency'
import { formatNumber } from '@/lib/format'

// eflow: 充值金额只在这里换算成界面文字，提交给后端的数值不经过这个文件。
//
// 后端的充值数量：TOKENS 模式是 Token 数，其余模式是「1 = 1 美元额度」的整数。
// 汇率为 1 时，数量与到账额度数值相同，直接用站点货币符号；汇率不为 1 时，数量写成美元，
// 到账额度再按站点货币显示，这样预设额、输入框和到账额度不会混用同一个数字表示两种钱。

type Translate = (key: string, options?: Record<string, unknown>) => string

const PLAIN = { digitsLarge: 2, digitsSmall: 4, abbreviate: false } as const

/** 输入框旁边的单位；TOKENS 模式返回 null，由调用方写「Token」。 */
export function getTopupUnitSymbol(): string | null {
  const { meta } = getCurrencyDisplay()
  if (meta.kind === 'tokens') return null
  return meta.exchangeRate === 1 ? meta.symbol : '$'
}

/** 充值数量，带单位。预设额、输入框提示、最低充值都用它。 */
export function formatTopupAmount(amount: number, t: Translate): string {
  const { meta } = getCurrencyDisplay()
  if (meta.kind === 'tokens') {
    return t('{{amount}} tokens', { amount: formatNumber(amount) })
  }
  if (meta.exchangeRate === 1) return formatLocalCurrencyAmount(amount, PLAIN)
  return new Intl.NumberFormat(undefined, {
    style: 'currency',
    currency: 'USD',
    currencyDisplay: 'narrowSymbol',
    minimumFractionDigits: 0,
    maximumFractionDigits: 2,
  }).format(amount)
}

/** 充值数量对应的到账额度（quota 单位），口径与后端 getTopUpQuotaWithDisplayType 一致。 */
export function getCreditedQuota(amount: number): number {
  const { config, meta } = getCurrencyDisplay()
  if (meta.kind === 'tokens') {
    return Math.trunc(amount / config.quotaPerUnit) * config.quotaPerUnit
  }
  return amount * config.quotaPerUnit
}

/** 到账额度，与余额用同一种货币显示。 */
export function formatCreditedQuota(quota: number, t: Translate): string {
  const { meta } = getCurrencyDisplay()
  if (meta.kind === 'tokens') {
    return t('{{amount}} tokens', { amount: formatNumber(quota) })
  }
  return formatQuotaWithCurrency(quota, PLAIN)
}

/** 按单价估算预设额价格时用的数量（TOKENS 模式要先折成美元额度）。 */
export function getPricingAmount(amount: number): number {
  const { config, meta } = getCurrencyDisplay()
  return meta.kind === 'tokens' ? amount / config.quotaPerUnit : amount
}
