// eflow: 数据仪表板设置 — /admin/overview/dashboard-settings
import { WithSystemOptions } from '../../components/with-system-options'
import { getContentSectionContent } from '@/features/system-settings/content/section-registry.tsx'
import type { ContentSettings } from '@/features/system-settings/types'

const defaults = {
  'console_setting.api_info': '[]',
  'console_setting.announcements': '[]',
  DataExportEnabled: false,
  DataExportDefaultTime: 'hour',
  DataExportInterval: 5,
} as unknown as ContentSettings

export default function DashboardSettingsTab() {
  return (
    <WithSystemOptions defaults={defaults}>
      {(settings) => getContentSectionContent('dashboard', settings)}
    </WithSystemOptions>
  )
}
