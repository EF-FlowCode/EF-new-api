// eflow: 货币与显示设置 — /admin/finance/currency
import { WithSystemOptions } from '../../components/with-system-options'
import { getGeneralSectionContent } from '@/features/system-settings/general/section-registry.tsx'
import type { GeneralSettings } from '@/features/system-settings/types'
import { parseCurrencyDisplayType } from '@/lib/currency'

const defaults = {
  QuotaPerUnit: 500000,
  USDExchangeRate: 7,
  'general_setting.quota_display_type': 'USD',
  'general_setting.custom_currency_symbol': '¤',
  'general_setting.custom_currency_exchange_rate': 1,
  DisplayInCurrencyEnabled: true,
} as unknown as GeneralSettings

export default function CurrencyTab() {
  return (
    <WithSystemOptions defaults={defaults}>
      {(settings) =>
        getGeneralSectionContent(
          'pricing',
          settings,
          parseCurrencyDisplayType(settings['general_setting.quota_display_type'] as string)
        )
      }
    </WithSystemOptions>
  )
}
