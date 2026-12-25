// eflow: 渠道亲和设置 — /admin/channels/affinity
import { WithSystemOptions } from '../../components/with-system-options'
import { getGeneralSectionContent } from '@/features/system-settings/general/section-registry.tsx'
import type { GeneralSettings } from '@/features/system-settings/types'
import { parseCurrencyDisplayType } from '@/lib/currency'

const defaults = {
  'channel_affinity_setting.enabled': false,
  'channel_affinity_setting.switch_on_success': true,
  'channel_affinity_setting.failover_on_channel_down': true,
  'channel_affinity_setting.max_entries': 100000,
  'channel_affinity_setting.default_ttl_seconds': 3600,
  'channel_affinity_setting.rules': '[]',
} as unknown as GeneralSettings

export default function AffinityTab() {
  return (
    <WithSystemOptions defaults={defaults}>
      {(settings) =>
        getGeneralSectionContent(
          'channel-affinity',
          settings,
          parseCurrencyDisplayType(settings['general_setting.quota_display_type'] as string)
        )
      }
    </WithSystemOptions>
  )
}
