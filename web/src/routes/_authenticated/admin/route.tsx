import { createFileRoute, redirect } from '@tanstack/react-router'
import { useAuthStore } from '@/stores/auth-store'
import { ROLE } from '@/lib/roles'
import { visibleObjects } from '@/features/admin/registry'

// eflow: /admin 及其子路径是管理端。客服起可进；
// /admin 落到当前角色能看到的第一个对象。
export const Route = createFileRoute('/_authenticated/admin')({
  beforeLoad: ({ location }) => {
    const role = useAuthStore.getState().auth.user?.role ?? 0
    if (role < ROLE.SUPPORT) throw redirect({ to: '/403' })
    if (location.pathname.replace(/\/+$/, '') === '/admin') {
      const first = visibleObjects(role)[0]
      throw redirect(
        first
          ? { to: '/admin/$object', params: { object: first.id } }
          : { to: '/403' }
      )
    }
  },
})
