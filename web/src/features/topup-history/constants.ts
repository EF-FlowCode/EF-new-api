import type { TopupStatus } from './types'

export const TOPUP_STATUS_VALUES: Exclude<TopupStatus, ''>[] = [
  'success',
  'pending',
  'failed',
  'expired',
]

const NEUTRAL_BADGE_CLASS =
  'border-muted-foreground/40 bg-muted/40 text-muted-foreground'

// label 是 i18n key（英文原文）
const TOPUP_STATUS_BADGE: Record<string, { label: string; className: string }> =
  {
    success: {
      label: 'Success',
      className:
        'border-emerald-500/40 bg-emerald-500/10 text-emerald-600 dark:text-emerald-400',
    },
    pending: {
      label: 'Pending',
      className:
        'border-amber-500/40 bg-amber-500/10 text-amber-600 dark:text-amber-400',
    },
    failed: {
      label: 'Failed',
      className:
        'border-rose-500/40 bg-rose-500/10 text-rose-600 dark:text-rose-400',
    },
    expired: { label: 'Expired', className: NEUTRAL_BADGE_CLASS },
  }

/** 未知状态原样显示状态值，用中性样式 */
export function getTopupStatusBadge(status: string): {
  label: string
  className: string
} {
  return (
    TOPUP_STATUS_BADGE[status] ?? {
      label: status,
      className: NEUTRAL_BADGE_CLASS,
    }
  )
}

const PAYMENT_METHOD_LABELS: Record<string, string> = {
  stripe: 'Stripe',
  creem: 'Creem',
  waffo: 'Waffo',
  alipay: 'Alipay',
  wxpay: 'WeChat Pay',
}

export function getPaymentMethodLabel(method: string | undefined): string {
  if (!method) return '—'
  return PAYMENT_METHOD_LABELS[method] ?? method
}
