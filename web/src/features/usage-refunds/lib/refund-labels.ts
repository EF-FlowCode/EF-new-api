// eflow: 返还状态与异常类型的展示文案（i18n key），各表共用。
import { BILLING_ANOMALY } from './refunds'

export const anomalyLabels: Record<number, string> = {
  [BILLING_ANOMALY.inputEstimated]: 'Input estimated',
  [BILLING_ANOMALY.outputEstimated]: 'Output estimated',
  [BILLING_ANOMALY.noUpstreamUsage]: 'No upstream usage (free)',
}

export const refundStatusLabels: Record<string, string> = {
  eligible: 'Eligible',
  already_refunded: 'Already refunded',
  client_gone: 'Client disconnected',
  not_charged: 'No charge',
  separate_billing: 'Separate billing',
  invalid_metadata: 'Invalid metadata',
  user_unavailable: 'User unavailable',
  permission_denied: 'Permission denied',
  missing: 'Not found',
}

export function refundStatusLabel(status: string) {
  return refundStatusLabels[status] ?? status
}
