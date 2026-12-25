// eflow: 公告与内容设置 — /admin/site/content（notice / announcements / api-info / faq / chat）
import { useAdminSection, AdminSectionSwitcher } from '../../components/admin-section-switcher'
import { WithSystemOptions } from '../../components/with-system-options'
import { getContentSectionContent } from '@/features/system-settings/content/section-registry.tsx'
import { getMaintenanceSectionContent } from '@/features/system-settings/maintenance/section-registry.tsx'
import { DEFAULT_MAINTENANCE_SETTINGS } from '@/features/system-settings/maintenance/config'
import type { ContentSettings } from '@/features/system-settings/types'
import { SITE_CONTENT_SECTIONS } from './section-refs'

const contentDefaults = {
  'console_setting.api_info': '[]',
  'console_setting.announcements': '[]',
  'console_setting.faq': '[]',
  'console_setting.api_info_enabled': true,
  'console_setting.announcements_enabled': true,
  'console_setting.faq_enabled': true,
  'console_setting.chat_link': '',
  DataExportEnabled: false,
  DataExportDefaultTime: 'hour',
  DataExportInterval: 5,
} as unknown as ContentSettings

function ContentSection({ sectionId }: { sectionId: string }) {
  if (sectionId === 'notice') {
    return (
      <WithSystemOptions defaults={DEFAULT_MAINTENANCE_SETTINGS}>
        {(settings) => getMaintenanceSectionContent('notice', settings, undefined, undefined)}
      </WithSystemOptions>
    )
  }
  return (
    <WithSystemOptions defaults={contentDefaults}>
      {(settings) =>
        getContentSectionContent(
          sectionId as Parameters<typeof getContentSectionContent>[0],
          settings
        )
      }
    </WithSystemOptions>
  )
}

export default function SiteContentTab() {
  const active = useAdminSection(SITE_CONTENT_SECTIONS)
  return (
    <div>
      <AdminSectionSwitcher sections={SITE_CONTENT_SECTIONS} active={active} />
      <ContentSection sectionId={active} />
    </div>
  )
}
