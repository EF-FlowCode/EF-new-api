import { useState } from 'react'
import { getRouteApi } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'
import {
  ServerDataTable,
  getSingleFilter,
  useServerTable,
} from '@/components/data-table'
import { fetchAuditLogs, type AuditLog, type AuditScope } from '../api'
import { AUDIT_CATEGORIES, auditCategoryLabel } from '../lib/audit-labels'
import { AuditLogDetailsDialog } from './audit-log-details-dialog'
import { useAuditLogsColumns } from './audit-logs-columns'

const route = getRouteApi('/_authenticated/audit-logs/')

type AuditLogsTableProps = {
  /** all：管理员看全站；self：只看自己（非管理员固定为 self） */
  scope: AuditScope
}

export function AuditLogsTable({ scope }: AuditLogsTableProps) {
  const { t } = useTranslation()
  const showUser = scope === 'all'
  const columns = useAuditLogsColumns(showUser)
  const [selected, setSelected] = useState<AuditLog | null>(null)

  const controller = useServerTable<AuditLog>({
    queryKey: ['audit-logs', scope],
    queryFn: (params, signal) => {
      const result = getSingleFilter(params, 'result')
      return fetchAuditLogs(
        scope,
        {
          page: params.page,
          pageSize: params.pageSize,
          category: getSingleFilter(params, 'category') as AuditLog['category'],
          success: result === undefined ? undefined : result === 'success',
          username: params.keyword || undefined,
          startTime: params.startTime,
          endTime: params.endTime,
        },
        signal
      )
    },
    columns,
    search: route.useSearch(),
    navigate: route.useNavigate(),
    defaultPageSize: 20,
    // 按用户名查只对全站视角有意义；只看自己时不显示搜索框
    searchKey: showUser ? 'username' : undefined,
    filters: [
      {
        columnId: 'category',
        title: t('Category'),
        options: AUDIT_CATEGORIES.map((category) => ({
          value: category,
          label: auditCategoryLabel(category, t),
        })),
      },
      {
        columnId: 'result',
        title: t('Result'),
        options: [
          { value: 'success', label: t('Success') },
          { value: 'failed', label: t('Failed') },
        ],
      },
    ],
    dateRange: true,
    getRowId: (log) => log.event_id,
    errorMessage: t('Failed to load audit records'),
  })

  return (
    <>
      <ServerDataTable
        controller={controller}
        searchPlaceholder={t('Exact username')}
        emptyTitle={t('No audit records')}
        onRowClick={setSelected}
      />
      <AuditLogDetailsDialog
        log={selected}
        onOpenChange={(open) => {
          if (!open) setSelected(null)
        }}
      />
    </>
  )
}
