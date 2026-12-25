import { createFileRoute, redirect } from '@tanstack/react-router'
import { useAuthStore } from '@/stores/auth-store'
import { ROLE } from '@/lib/roles'
import { Dashboard } from '@/features/dashboard'
import {
  DASHBOARD_SECTION_IDS,
  DASHBOARD_DEFAULT_SECTION,
} from '@/features/dashboard/section-registry'

export const Route = createFileRoute('/_authenticated/dashboard/$section')({
  beforeLoad: ({ params }) => {
    // 旧网址：用户消费统计已移到管理端
    const role = useAuthStore.getState().auth.user?.role ?? 0
    if (params.section === 'users' && role >= ROLE.ADMIN) {
      throw redirect({
        to: '/admin/$object/$tab',
        params: { object: 'overview', tab: 'analytics' },
        search: { view: 'users' },
      })
    }
    const validSections = DASHBOARD_SECTION_IDS as unknown as string[]
    if (!validSections.includes(params.section)) {
      throw redirect({
        to: '/dashboard/$section',
        params: { section: DASHBOARD_DEFAULT_SECTION },
      })
    }
  },
  component: Dashboard,
})
