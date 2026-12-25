/** 用户端看板的分区；用户消费统计只在管理端 /admin/overview/analytics?view=users */
export const DASHBOARD_SECTION_IDS = ['overview', 'models'] as const

export type DashboardSectionId = (typeof DASHBOARD_SECTION_IDS)[number]

export const DASHBOARD_DEFAULT_SECTION: DashboardSectionId = 'overview'
