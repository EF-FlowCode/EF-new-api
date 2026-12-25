// eflow: 邮件配置 — /admin/site/email（SMTP + 邮件模板）
import { useAdminSection, AdminSectionSwitcher } from '../../components/admin-section-switcher'
import { WithSystemOptions } from '../../components/with-system-options'
import { getIntegrationsSectionContent } from '@/features/system-settings/integrations/section-registry.tsx'
import type { IntegrationSettings } from '@/features/system-settings/types'
import { SITE_EMAIL_SECTIONS } from './section-refs'

const defaults = {
  SMTPServer: '',
  SMTPPort: '',
  SMTPAccount: '',
  SMTPFrom: '',
  SMTPToken: '',
  SMTPArchiveBcc: '',
  SMTPSSLEnabled: false,
  SMTPStartTLSEnabled: false,
  SMTPInsecureSkipVerify: false,
  SMTPForceAuthLogin: false,
} as unknown as IntegrationSettings

export default function SiteEmailTab() {
  const active = useAdminSection(SITE_EMAIL_SECTIONS)
  return (
    <div>
      <AdminSectionSwitcher sections={SITE_EMAIL_SECTIONS} active={active} />
      <WithSystemOptions defaults={defaults}>
        {(settings) =>
          getIntegrationsSectionContent(
            active as Parameters<typeof getIntegrationsSectionContent>[0],
            settings
          )
        }
      </WithSystemOptions>
    </div>
  )
}
