// eflow: 渠道自动禁用与告警设置 — /admin/channels/health
import { WithSystemOptions } from '../../components/with-system-options'
import { getIntegrationsSectionContent } from '@/features/system-settings/integrations/section-registry.tsx'
import type { IntegrationSettings } from '@/features/system-settings/types'

const defaults = {
  ChannelDisableThreshold: '',
  AutomaticDisableChannelEnabled: false,
  AutomaticEnableChannelEnabled: false,
  AutomaticDisableKeywords: '',
  AutomaticDisableStatusCodes: '401',
  'monitor_setting.auto_test_channel_enabled': false,
  'monitor_setting.auto_test_channel_minutes': 10,
  'monitor_setting.channel_test_mode': 'scheduled_all',
  'monitor_setting.channel_test_concurrency': 1,
} as unknown as IntegrationSettings

export default function HealthTab() {
  return (
    <WithSystemOptions defaults={defaults}>
      {(settings) => getIntegrationsSectionContent('monitoring', settings)}
    </WithSystemOptions>
  )
}

