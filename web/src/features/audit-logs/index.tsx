import { useTranslation } from 'react-i18next'
import { useAdminView } from '@/hooks/use-admin-view'
import { SectionPageLayout } from '@/components/layout'
import { AuditLogsTable } from './components/audit-logs-table'

// eflow: /admin/logs/audit 看全站，/audit-logs 只看自己（管理员也一样）。

export function AuditLogs() {
  const { t } = useTranslation()
  const scope = useAdminView() ? 'all' : 'self'

  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>{t('Audit Logs')}</SectionPageLayout.Title>
      <SectionPageLayout.Description>
        {t(
          'Your sign-ins, security changes and access token calls. Records are kept permanently.'
        )}
      </SectionPageLayout.Description>
      <SectionPageLayout.Content>
        <AuditLogsTable scope={scope} />
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
