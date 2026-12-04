import { getRouteApi } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'
import { useIsAdmin } from '@/hooks/use-admin'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { SectionPageLayout } from '@/components/layout'
import type { AuditScope } from './api'
import { AuditLogsTable } from './components/audit-logs-table'

const route = getRouteApi('/_authenticated/audit-logs/')

export function AuditLogs() {
  const { t } = useTranslation()
  const isAdmin = useIsAdmin()
  const search = route.useSearch()
  const navigate = route.useNavigate()
  // 只有管理员能看全站记录；其他人不管 URL 怎么写都只看自己的
  const scope: AuditScope = isAdmin && search.scope !== 'self' ? 'all' : 'self'

  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>{t('Audit Logs')}</SectionPageLayout.Title>
      <SectionPageLayout.Description>
        {t(
          'Sign-ins, security changes, administrative writes and access token calls. Records are kept permanently.'
        )}
      </SectionPageLayout.Description>
      {isAdmin && (
        <SectionPageLayout.Actions>
          <Tabs
            value={scope}
            onValueChange={(value) =>
              navigate({
                search: (previous) => ({
                  ...previous,
                  page: undefined,
                  username: undefined,
                  scope: value === 'self' ? 'self' : undefined,
                }),
              })
            }
          >
            <TabsList aria-label={t('View scope')}>
              <TabsTrigger value='all'>{t('All')}</TabsTrigger>
              <TabsTrigger value='self'>{t('Only Mine')}</TabsTrigger>
            </TabsList>
          </Tabs>
        </SectionPageLayout.Actions>
      )}
      <SectionPageLayout.Content>
        <AuditLogsTable scope={scope} />
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
