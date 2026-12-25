// eflow: 日志维护设置 — /admin/logs/settings
import { WithSystemOptions } from '../../components/with-system-options'
import { getMaintenanceSectionContent } from '@/features/system-settings/maintenance/section-registry.tsx'
import { DEFAULT_MAINTENANCE_SETTINGS } from '@/features/system-settings/maintenance/config'

export default function LogsSettingsTab() {
  return (
    <WithSystemOptions defaults={DEFAULT_MAINTENANCE_SETTINGS}>
      {(settings) => getMaintenanceSectionContent('logs', settings, undefined, undefined)}
    </WithSystemOptions>
  )
}
