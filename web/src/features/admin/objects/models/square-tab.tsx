// eflow: 模型广场与端点显示设置 — /admin/models/square
// 端点分组覆盖（PricingGroupEndpointOverrides）与上下文窗口（ModelContextWindows）
// 都在 general/pricing 分区里；模型广场排序入口保留在模型列表的「⋯」菜单。
import { WithSystemOptions } from '../../components/with-system-options'
import { getGeneralSectionContent } from '@/features/system-settings/general/section-registry.tsx'
import type { GeneralSettings } from '@/features/system-settings/types'
import { parseCurrencyDisplayType } from '@/lib/currency'

const defaults = {
  PricingGroupEndpointOverrides: '{}',
  ModelContextWindows: '{}',
  QuotaPerUnit: 500000,
  USDExchangeRate: 7,
  'general_setting.quota_display_type': 'USD',
  DisplayInCurrencyEnabled: true,
} as unknown as GeneralSettings

export default function SquareTab() {
  return (
    <WithSystemOptions defaults={defaults}>
      {(settings) =>
        getGeneralSectionContent(
          'pricing',
          settings,
          parseCurrencyDisplayType(
            settings['general_setting.quota_display_type'] as string
          )
        )
      }
    </WithSystemOptions>
  )
}

