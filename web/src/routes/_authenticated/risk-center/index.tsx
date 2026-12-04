import z from 'zod'
import { createFileRoute, redirect } from '@tanstack/react-router'
import { useAuthStore } from '@/stores/auth-store'
import { ROLE } from '@/lib/roles'
import { RiskCenter } from '@/features/risk-center'
import { RISK_TABS, RISK_VIEW_IDS } from '@/features/risk-center/lib/tabs'

const pageParam = z.number().int().positive().optional().catch(1)
const pageSizeParam = z.number().int().positive().optional().catch(10)

const keywordParam = z.string().optional().catch('')
const scopeParam = z.enum(['token', 'user']).optional().catch(undefined)

const riskCenterSearchSchema = z.object({
  // 外层标签与内层视图；默认项不写进 URL，非法值按默认处理
  tab: z.enum(RISK_TABS).optional().catch(undefined),
  view: z.enum(RISK_VIEW_IDS).optional().catch(undefined),
  // 分发检测 · 主体
  subjectsPage: pageParam,
  subjectsPageSize: pageSizeParam,
  subjectsKeyword: keywordParam,
  subjectsScope: scopeParam,
  subjectsStatus: z
    .enum(['normal', 'observe', 'blocked'])
    .optional()
    .catch(undefined),
  // 分发检测 · 事件
  distributionIncidentsPage: pageParam,
  distributionIncidentsPageSize: pageSizeParam,
  distributionIncidentsKeyword: keywordParam,
  distributionIncidentsScope: scopeParam,
  distributionIncidentsAction: z
    .enum(['allow', 'observe', 'block'])
    .optional()
    .catch(undefined),
  enforcementCountersPage: pageParam,
  enforcementCountersPageSize: pageSizeParam,
  enforcementIncidentsPage: pageParam,
  enforcementIncidentsPageSize: pageSizeParam,
  moderationIncidentsPage: pageParam,
  moderationIncidentsPageSize: pageSizeParam,
})

export const Route = createFileRoute('/_authenticated/risk-center/')({
  beforeLoad: () => {
    const { auth } = useAuthStore.getState()
    if (!auth.user || auth.user.role < ROLE.ADMIN) {
      throw redirect({ to: '/403' })
    }
  },
  validateSearch: riskCenterSearchSchema,
  component: RiskCenter,
})
