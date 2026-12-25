// eflow: 性能设置 — /admin/monitoring/performance
import { WithSystemOptions } from '../../components/with-system-options'
import { getMaintenanceSectionContent } from '@/features/system-settings/maintenance/section-registry.tsx'
import { DEFAULT_MAINTENANCE_SETTINGS } from '@/features/system-settings/maintenance/config'

export default function MonitoringPerformanceTab() {
  return (
    <WithSystemOptions defaults={DEFAULT_MAINTENANCE_SETTINGS}>
      {(settings) => getMaintenanceSectionContent('performance', settings, undefined, undefined)}
    </WithSystemOptions>
  )
}
