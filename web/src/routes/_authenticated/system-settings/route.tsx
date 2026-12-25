import { createFileRoute, redirect } from '@tanstack/react-router'
import { useAuthStore } from '@/stores/auth-store'
import { ROLE } from '@/lib/roles'
import { legacySettingsRedirect } from '@/features/admin/registry'

// eflow: /system-settings 整个区已合并进 /admin/<object>/<tab>。
// 旧 /system-settings/<area>/<section> 路由各自重定向（见同目录下各 area 文件）。
export const Route = createFileRoute('/_authenticated/system-settings')({
  beforeLoad: () => {
    const { auth } = useAuthStore.getState()
    if (auth.user?.role !== ROLE.SUPER_ADMIN) {
      throw redirect({ to: '/403' })
    }
    throw redirect({
      ...legacySettingsRedirect('general', 'system-info', 'site', 'info'),
      replace: true,
    })
  },
})
