// eflow: 分组监控规则设置 — /admin/monitoring/rules
import { WithSystemOptions } from '../../components/with-system-options'
import { getIntegrationsSectionContent } from '@/features/system-settings/integrations/section-registry.tsx'
import type { IntegrationSettings } from '@/features/system-settings/types'

const defaults = {
  GroupMonitoringEnabled: false,
  'group_monitoring.sample_rate': 1,
  'group_monitoring.window_minutes': 60,
  'group_monitoring.error_threshold': 0.3,
} as unknown as IntegrationSettings

export default function MonitoringRulesTab() {
  return (
    <WithSystemOptions defaults={defaults}>
      {(settings) => getIntegrationsSectionContent('group-monitoring', settings)}
    </WithSystemOptions>
  )
}
