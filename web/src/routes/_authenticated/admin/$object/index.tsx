import { createFileRoute, redirect } from '@tanstack/react-router'
import { useAuthStore } from '@/stores/auth-store'
import { findAdminObject, visibleTabs } from '@/features/admin/registry'

// /admin/<object> → 该对象第一个可见标签
export const Route = createFileRoute('/_authenticated/admin/$object/')({
  beforeLoad: ({ params }) => {
    const role = useAuthStore.getState().auth.user?.role ?? 0
    const object = findAdminObject(params.object)
    const first = object ? visibleTabs(object, role)[0] : undefined
    throw redirect(
      first
        ? {
            to: '/admin/$object/$tab',
            params: { object: params.object, tab: first.id },
          }
        : { to: '/admin' }
    )
  },
})
