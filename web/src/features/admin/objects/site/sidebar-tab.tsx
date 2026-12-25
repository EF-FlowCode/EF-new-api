// eflow: 侧栏模块设置 — /admin/site/sidebar
import { WithSystemOptions } from '../../components/with-system-options'
import { getMaintenanceSectionContent } from '@/features/system-settings/maintenance/section-registry.tsx'
import { DEFAULT_MAINTENANCE_SETTINGS } from '@/features/system-settings/maintenance/config'

export default function SiteSidebarTab() {
  return (
    <WithSystemOptions defaults={DEFAULT_MAINTENANCE_SETTINGS}>
      {(settings) => getMaintenanceSectionContent('sidebar-modules', settings, undefined, undefined)}
    </WithSystemOptions>
  )
}
