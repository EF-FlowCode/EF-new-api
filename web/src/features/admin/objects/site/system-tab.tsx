// eflow: 系统行为与维护设置 — /admin/site/system（behavior / update-checker / checkin / drawing / uptime-kuma / worker）
import { useAdminSection, AdminSectionSwitcher } from '../../components/admin-section-switcher'
import { WithSystemOptions } from '../../components/with-system-options'
import { getGeneralSectionContent } from '@/features/system-settings/general/section-registry.tsx'
import { getContentSectionContent } from '@/features/system-settings/content/section-registry.tsx'
import { getMaintenanceSectionContent } from '@/features/system-settings/maintenance/section-registry.tsx'
import { getIntegrationsSectionContent } from '@/features/system-settings/integrations/section-registry.tsx'
import { DEFAULT_MAINTENANCE_SETTINGS } from '@/features/system-settings/maintenance/config'
import type { GeneralSettings, ContentSettings, IntegrationSettings } from '@/features/system-settings/types'
import { parseCurrencyDisplayType } from '@/lib/currency'
import { SITE_SYSTEM_SECTIONS } from './section-refs'

const generalDefaults = {
  DefaultCollapseSidebar: false,
  DemoSiteEnabled: false,
  SelfUseModeEnabled: false,
  'checkin_setting.enabled': false,
  'checkin_setting.min_quota': 1000,
  'checkin_setting.max_quota': 10000,
  'general_setting.quota_display_type': 'USD',
} as unknown as GeneralSettings

const contentDefaults = {
  'console_setting.uptime_kuma_groups': '[]',
  'console_setting.uptime_kuma_enabled': false,
} as unknown as ContentSettings

const integrationDefaults = {
  WorkerUrl: '',
  WorkerValidKey: '',
  WorkerAllowHttpImageRequestEnabled: false,
} as unknown as IntegrationSettings

function SystemSection({ sectionId }: { sectionId: string }) {
  if (sectionId === 'behavior' || sectionId === 'checkin') {
    return (
      <WithSystemOptions defaults={generalDefaults}>
        {(settings) =>
          getGeneralSectionContent(
            sectionId as Parameters<typeof getGeneralSectionContent>[0],
            settings,
            parseCurrencyDisplayType(settings['general_setting.quota_display_type'] as string)
          )
        }
      </WithSystemOptions>
    )
  }
  if (sectionId === 'update-checker') {
    return (
      <WithSystemOptions defaults={DEFAULT_MAINTENANCE_SETTINGS}>
        {(settings) => getMaintenanceSectionContent('update-checker', settings, undefined, undefined)}
      </WithSystemOptions>
    )
  }
  if (sectionId === 'drawing' || sectionId === 'uptime-kuma') {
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
  if (sectionId === 'worker') {
    return (
      <WithSystemOptions defaults={integrationDefaults}>
        {(settings) => getIntegrationsSectionContent('worker', settings)}
      </WithSystemOptions>
    )
  }
  return null
}

export default function SiteSystemTab() {
  const active = useAdminSection(SITE_SYSTEM_SECTIONS)
  return (
    <div>
      <AdminSectionSwitcher sections={SITE_SYSTEM_SECTIONS} active={active} />
      <SystemSection sectionId={active} />
    </div>
  )
}
