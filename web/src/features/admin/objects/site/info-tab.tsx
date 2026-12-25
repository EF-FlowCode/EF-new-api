// eflow: 站点信息设置 — /admin/site/info
import { WithSystemOptions } from '../../components/with-system-options'
import { getGeneralSectionContent } from '@/features/system-settings/general/section-registry.tsx'
import type { GeneralSettings } from '@/features/system-settings/types'
import { parseCurrencyDisplayType } from '@/lib/currency'

const defaults = {
  SystemName: 'New API',
  Logo: '',
  Footer: '',
  About: '',
  HomePageContent: '',
  ServerAddress: '',
  GroupMonitoringURL: '',
  'legal.user_agreement': '',
  'legal.privacy_policy': '',
} as unknown as GeneralSettings

export default function SiteInfoTab() {
  return (
    <WithSystemOptions defaults={defaults}>
      {(settings) =>
        getGeneralSectionContent(
          'system-info',
          settings,
          parseCurrencyDisplayType(settings['general_setting.quota_display_type'] as string)
        )
      }
    </WithSystemOptions>
  )
}
