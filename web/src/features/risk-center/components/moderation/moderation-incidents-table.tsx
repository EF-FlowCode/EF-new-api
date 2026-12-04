import { getRouteApi } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'
import { ServerDataTable, useServerTable } from '@/components/data-table'
import { fetchModerationIncidents } from '../../api'
import type { ModerationIncident } from '../../types'
import { useModerationIncidentsColumns } from './moderation-incidents-columns'

const route = getRouteApi('/_authenticated/risk-center/')

type ModerationIncidentsTableProps = {
  /** 所在视图不可见时不请求 */
  enabled?: boolean
}

/**
 * 内容审核 · 事件列表。URL 参数前缀 moderationIncidents。
 * 后端支持按分组 / 来源 / 关键字等筛选，前端目前只传分页。
 */
export function ModerationIncidentsTable({
  enabled = true,
}: ModerationIncidentsTableProps) {
  const { t } = useTranslation()
  const columns = useModerationIncidentsColumns()

  const controller = useServerTable<ModerationIncident>({
    queryKey: ['risk-center', 'moderation-incidents'],
    queryFn: (params, signal) =>
      fetchModerationIncidents(
        { page: params.page, pageSize: params.pageSize },
        signal
      ),
    columns,
    search: route.useSearch(),
    navigate: route.useNavigate(),
    paramPrefix: 'moderationIncidents',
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
