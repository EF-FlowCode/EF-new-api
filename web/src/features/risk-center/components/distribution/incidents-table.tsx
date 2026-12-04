import { getRouteApi } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'
import {
  ServerDataTable,
  getSingleFilter,
  useServerTable,
} from '@/components/data-table'
import { fetchIncidents } from '../../api'
import type { RiskIncident } from '../../types'
import { useIncidentsColumns } from './incidents-columns'

const route = getRouteApi('/_authenticated/risk-center/')

type IncidentsTableProps = {
  /** 所在视图不可见时不请求 */
  enabled?: boolean
}

/**
 * 分发检测 · 事件列表。URL 参数前缀 distributionIncidents
 * （distributionIncidentsPage / distributionIncidentsAction …）
 */
export function IncidentsTable({ enabled = true }: IncidentsTableProps) {
  const { t } = useTranslation()
  const columns = useIncidentsColumns()

  const controller = useServerTable<RiskIncident>({
    queryKey: ['risk-center', 'distribution-incidents'],
    queryFn: (params, signal) =>
      fetchIncidents(
        {
          page: params.page,
          pageSize: params.pageSize,
          scope: getSingleFilter(params, 'scope'),
          action: getSingleFilter(params, 'action'),
          keyword: params.keyword,
        },
        signal
      ),
    columns,
    search: route.useSearch(),
    navigate: route.useNavigate(),
    paramPrefix: 'distributionIncidents',
    defaultPageSize: 10,
    searchKey: 'keyword',
    filters: [
      {
        columnId: 'scope',
        title: t('Scope'),
        options: [
          { value: 'token', label: t('API key') },
          { value: 'user', label: t('User') },
        ],
      },
      {
        columnId: 'action',
        title: t('Decision'),
        options: [
          { value: 'allow', label: t('Allow') },
          { value: 'observe', label: t('Observe') },
          { value: 'block', label: t('Block') },
        ],
      },
    ],
    getRowId: (incident) => String(incident.id),
    errorMessage: t('Failed to load incidents'),
    enabled,
  })

  return (
    <ServerDataTable
      controller={controller}
      searchPlaceholder={t('Keyword')}
      emptyTitle={t('No incidents')}
      pagination='inline'
    />
  )
}
