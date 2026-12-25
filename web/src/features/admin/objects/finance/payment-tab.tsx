// eflow: 支付网关设置 — /admin/finance/payment
import { WithSystemOptions } from '../../components/with-system-options'
import { getIntegrationsSectionContent } from '@/features/system-settings/integrations/section-registry.tsx'
import type { IntegrationSettings } from '@/features/system-settings/types'

const defaults = {
  PaymentType: '',
  EpayId: '',
  EpayKey: '',
  EpayApiUrl: '',
  'creem.api_key': '',
  'creem.webhook_secret': '',
  'creem.products': '[]',
  'waffo.api_key': '',
  'stripe.publishable_key': '',
  'stripe.secret_key': '',
  'stripe.webhook_secret': '',
  TopUpAmountTiers: '',
  'payment_setting.amount_discount': '{}',
} as unknown as IntegrationSettings

export default function PaymentTab() {
  return (
    <WithSystemOptions defaults={defaults}>
      {(settings) => getIntegrationsSectionContent('payment', settings)}
    </WithSystemOptions>
  )
}
