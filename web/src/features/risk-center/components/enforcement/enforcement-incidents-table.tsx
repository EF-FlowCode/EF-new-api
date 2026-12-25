import { useSearch, useNavigate } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'
import { ServerDataTable, useServerTable } from '@/components/data-table'
import { fetchEnforcementIncidents } from '../../api'
import type { EnforcementIncident } from '../../types'
import { useEnforcementIncidentsColumns } from './enforcement-incidents-columns'

// eflow: 宽松读取 search，兼容 /risk-center 与 /admin/security/enforcement。

type EnforcementIncidentsTableProps = {
  /** 所在视图不可见时不请求 */
  enabled?: boolean
}

/**
 * 执行 · 事件列表。URL 参数前缀 enforcementIncidents。
 * 后端支持按分组 / 来源 / 动作 / 关键字等筛选，前端目前只传分页。
 */
export function EnforcementIncidentsTable({
  enabled = true,
}: EnforcementIncidentsTableProps) {
  const { t } = useTranslation()
  const columns = useEnforcementIncidentsColumns()

  const controller = useServerTable<EnforcementIncident>({
    queryKey: ['risk-center', 'enforcement-incidents'],
    queryFn: (params, signal) =>
      fetchEnforcementIncidents(
        { page: params.page, pageSize: params.pageSize },
        signal
      ),
    columns,
    search: useSearch({ strict: false }),
    navigate: useNavigate() as never,
    paramPrefix: 'enforcementIncidents',
    defaultPageSize: 10,
    getRowId: (incident) => String(incident.id),
    errorMessage: t('Failed to load incidents'),
    enabled,
  })

  return (
    <ServerDataTable
      controller={controller}
      emptyTitle={t('No incidents')}
      pagination='inline'
    />
  )
}
