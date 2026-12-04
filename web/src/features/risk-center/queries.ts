import { useEffect } from 'react'
import { useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { getRequestErrorMessage } from '@/lib/api'
import {
  fetchEnforcementConfig,
  fetchEnforcementOverview,
  fetchModerationCategories,
  fetchModerationConfig,
  fetchModerationOverview,
  fetchModerationQueueStats,
  fetchModerationRules,
  fetchOverview,
  fetchRiskGroups,
  fetchRules,
} from './api'
import type { ModerationQueueStats } from './types'

/**
 * 风险中心里非分页数据（概览、规则、配置）的查询。
 * 与迁移前的手动请求保持同样的节奏：进入标签时取一次，之后只在用户点刷新或
 * 写操作成功后重取；失败直接提示，不静默重试、不跳整页 500；离开标签即丢弃缓存。
 */
const MANUAL_QUERY_OPTIONS = {
  retry: false,
  refetchOnWindowFocus: false,
  staleTime: 0,
  gcTime: 0,
  meta: { handlesServerError: true },
} as const

function useQueryErrorToast(
  query: { error: unknown; errorUpdatedAt: number },
  fallbackMessage: string
) {
  const { error, errorUpdatedAt } = query
  useEffect(() => {
    if (!error) return
    toast.error(getRequestErrorMessage(error, fallbackMessage))
    // errorUpdatedAt 变化代表又失败了一次，需要再次提示
  }, [error, errorUpdatedAt, fallbackMessage])
}

/** 分发检测：概览计数 + 分组 + 规则，三者一起取、一起刷新 */
export function useDistributionSummary() {
  const { t } = useTranslation()
  const query = useQuery({
    queryKey: ['risk-center', 'distribution', 'summary'],
    queryFn: async () => {
      const [overview, groups, rules] = await Promise.all([
        fetchOverview(),
        fetchRiskGroups(),
        fetchRules(),
      ])
      return { overview, groups, rules }
    },
    ...MANUAL_QUERY_OPTIONS,
  })
  useQueryErrorToast(query, t('Failed to load overview'))
  return query
}

/**
 * 内容审核：概览计数 + 队列状态 + 审核分类 + 规则，一起取、一起刷新。
 * 队列状态取不到不算失败，按空值显示。
 */
export function useModerationSummary() {
  const { t } = useTranslation()
  const query = useQuery({
    queryKey: ['risk-center', 'moderation', 'summary'],
    queryFn: async () => {
      const [overview, queueStats, categories, rules] = await Promise.all([
        fetchModerationOverview(),
        fetchModerationQueueStats().catch((): ModerationQueueStats => ({})),
        fetchModerationCategories(),
        fetchModerationRules(),
      ])
      return { overview, queueStats, categories, rules }
    },
    ...MANUAL_QUERY_OPTIONS,
  })
  useQueryErrorToast(query, t('Failed to load moderation data'))
  return query
}

/**
 * 内容审核配置：只在进入标签时取一次，给配置表单做初始值。
 * 表单里是用户正在编辑的内容，之后的刷新不能把它覆盖掉，所以与概览分开取。
 */
export function useModerationConfig() {
  const { t } = useTranslation()
  const query = useQuery({
    queryKey: ['risk-center', 'moderation', 'config'],
    queryFn: fetchModerationConfig,
    ...MANUAL_QUERY_OPTIONS,
    staleTime: Infinity,
  })
  useQueryErrorToast(query, t('Failed to load moderation data'))
  return query
}

/**
 * 执行：概览计数 + 配置，一起取。配置给表单做初始值，取到后不再自动重取
 * （没取到时页面上有刷新按钮）。
 */
export function useEnforcementSummary() {
  const { t } = useTranslation()
  const query = useQuery({
    queryKey: ['risk-center', 'enforcement', 'summary'],
    queryFn: async () => {
      const [overview, config] = await Promise.all([
        fetchEnforcementOverview(),
        fetchEnforcementConfig(),
      ])
      return { overview, config }
    },
    ...MANUAL_QUERY_OPTIONS,
    staleTime: Infinity,
  })
  useQueryErrorToast(query, t('Failed to load enforcement data'))
  return query
}
