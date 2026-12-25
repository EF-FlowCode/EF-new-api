import z from 'zod'
import { createFileRoute, redirect } from '@tanstack/react-router'
import { useAuthStore } from '@/stores/auth-store'
import { AdminObjectPage } from '@/features/admin'
import { findAdminObject, visibleTabs } from '@/features/admin/registry'

// /admin/<object>/<tab>。各标签自己的筛选 / 分页参数放在 search 里（passthrough）。
export const Route = createFileRoute('/_authenticated/admin/$object/$tab')({
  validateSearch: z.object({ section: z.string().optional() }).passthrough(),
  beforeLoad: ({ params }) => {
    const role = useAuthStore.getState().auth.user?.role ?? 0
    const object = findAdminObject(params.object)
    if (!object) throw redirect({ to: '/admin' })
    const tabs = visibleTabs(object, role)
    if (!tabs.some((t) => t.id === params.tab)) {
      const first = tabs[0]
      throw redirect(
        first
          ? {
              to: '/admin/$object/$tab',
              params: { object: object.id, tab: first.id },
            }
          : { to: '/admin' }
      )
    }
  },
  component: AdminObjectPage,
})
