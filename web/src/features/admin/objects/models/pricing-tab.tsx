// eflow: 模型定价设置 — /admin/models/pricing
import { WithSystemOptions } from '../../components/with-system-options'
import { getModelsSectionContent } from '@/features/system-settings/models/section-registry.tsx'
import type { ModelSettings } from '@/features/system-settings/types'

const defaults = {
  ModelPrice: '',
  ModelRatio: '',
  CacheRatio: '',
  CreateCacheRatio: '',
  CompletionRatio: '',
  ImageRatio: '',
  BatchInputRatio: '',
  AudioRatio: '',
  AudioCompletionRatio: '',
  ExposeRatioEnabled: false,
  'billing_setting.billing_mode': '{}',
  'billing_setting.billing_expr': '{}',
  'billing_setting.task_expressions': '{}',
  'tool_price_setting.prices': '{}',
  'payment_setting.amount_discount': '{}',
  TopupGroupRatio: '',
  GroupRatio: '',
} as unknown as ModelSettings

export default function PricingTab() {
  return (
    <WithSystemOptions defaults={defaults}>
      {(settings) => getModelsSectionContent('ratio', settings)}
    </WithSystemOptions>
  )
}
