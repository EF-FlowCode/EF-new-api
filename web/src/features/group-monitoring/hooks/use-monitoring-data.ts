import { useState } from 'react'
import { queryOptions, useQuery, type QueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { getRequestErrorMessage } from '@/lib/api'
import {
  fetchGroupHistory,
  fetchGroups,
  fetchMonitoringModels,
  refreshAdminMonitoring,
} from '../api'
import { appendLatestSample } from '../lib/group-status'
import type { GroupHistory } from '../types'

const POLL_INTERVAL_MS = 60 * 1000
// 后端收到刷新请求后异步统计，通常几秒内完成；等一下再读，否则读到的还是旧数据
const AGGREGATION_WAIT_MS = 3000

export const MONITORING_QUERY_KEY = ['group-monitoring'] as const

const historyKey = (admin: boolean, groupName: string) =>
  [...MONITORING_QUERY_KEY, 'history', admin, groupName] as const

/**
 * 每个分组的历史只请求一次，之后由轮询列表时续接（见 loadGroups）。
 * 失败不立即重试：分组多时会成倍增加请求、触发限流，下一次轮询会再取。
 */
export function groupHistoryOptions(admin: boolean, groupName: string) {
  return queryOptions({
    queryKey: historyKey(admin, groupName),
    queryFn: () => fetchGroupHistory(admin, groupName, { strict: true }),
    staleTime: Infinity,
    retry: false,
    meta: { handlesServerError: true },
  })
}

async function loadGroups(admin: boolean, client: QueryClient) {
  const result = await fetchGroups(admin)
  for (const group of result.groups) {
    const queryKey = historyKey(admin, group.group_name)
    const state = client.getQueryState<GroupHistory>(queryKey)
    if (!state) continue
    if (state.status === 'error') {
      void client.invalidateQueries({ queryKey })
      continue
    }
    if (!state.data) continue
    const next = appendLatestSample(state.data, group)
    if (next === null) void client.invalidateQueries({ queryKey })
    else if (next !== state.data) client.setQueryData(queryKey, next)
  }
  return result
}

/** 每分钟轮询两个请求（分组列表、模型指标）；页面不可见时暂停 */
export function useMonitoringData(admin: boolean) {
  const { t } = useTranslation()
  const [refreshing, setRefreshing] = useState(false)

  const groupsQuery = useQuery({
    queryKey: [...MONITORING_QUERY_KEY, 'groups', admin],
    queryFn: ({ client }) => loadGroups(admin, client),
    staleTime: POLL_INTERVAL_MS,
    refetchInterval: POLL_INTERVAL_MS,
    retry: 1,
    meta: { handlesServerError: true },
  })
  const hasGroups = (groupsQuery.data?.groups.length ?? 0) > 0

  const modelsQuery = useQuery({
    queryKey: [...MONITORING_QUERY_KEY, 'models', admin],
    queryFn: ({ signal }) => fetchMonitoringModels(admin, signal),
    enabled: hasGroups,
    staleTime: POLL_INTERVAL_MS,
    refetchInterval: POLL_INTERVAL_MS,
    retry: 1,
    meta: { handlesServerError: true },
  })

  // 管理端先让后端重新统计，用户端只重新读取
  const refresh = async () => {
    setRefreshing(true)
    try {
      if (admin) {
        try {
          await refreshAdminMonitoring()
          toast.success(
            t('Refresh triggered, data will update in a few seconds')
          )
          await new Promise((resolve) =>
            setTimeout(resolve, AGGREGATION_WAIT_MS)
          )
        } catch (error) {
          toast.error(getRequestErrorMessage(error, t('Refresh failed')))
        }
      }
      await Promise.all([
        groupsQuery.refetch(),
        hasGroups ? modelsQuery.refetch() : undefined,
      ])
    } finally {
      setRefreshing(false)
    }
  }

  return { groupsQuery, modelsQuery, refresh, refreshing }
}
