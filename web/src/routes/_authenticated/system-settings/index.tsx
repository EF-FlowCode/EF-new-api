import { createFileRoute, redirect } from '@tanstack/react-router'
import { getSystemSettingsLandingUrl } from '@/components/layout/config/admin-domains'

// eflow: 落到侧栏「系统设置」分组的第一项，与头像菜单的「系统设置」一致。
export const Route = createFileRoute('/_authenticated/system-settings/')({
  beforeLoad: () => {
    throw redirect({
      to: getSystemSettingsLandingUrl(),
    })
  },
})
