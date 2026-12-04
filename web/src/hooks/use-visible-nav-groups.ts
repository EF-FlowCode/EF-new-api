import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'
import { useAuthStore } from '@/stores/auth-store'
import { useActiveWorkspaceId } from '@/hooks/use-active-workspace'
import { useSidebarConfig } from '@/hooks/use-sidebar-config'
import { useSidebarData } from '@/hooks/use-sidebar-data'
import {
  filterNavGroupsByRole,
  filterNavGroupsForGuest,
} from '@/components/layout/lib/nav-visibility'
import {
  getWorkspaceNavGroups,
  WORKSPACE_IDS,
} from '@/components/layout/lib/workspace-registry'
import { canUseAdminWorkspace } from '@/components/layout/lib/workspace-resolution'
import type { NavGroup } from '@/components/layout/types'

export type WorkspaceNavGroups = {
  /** 默认（用户）工作区 */
  user: NavGroup[]
  /** 管理工作区；没有管理权限时为空 */
  admin: NavGroup[]
}

/**
 * 两个工作区里当前用户真正能看到的导航分组。
 *   - 用户工作区：侧栏模块配置（站长开关 × 个人开关）→ 角色（minRole）→ 访客只留公开页。
 *   - 管理工作区：只按角色（minRole）过滤，不受侧栏模块开关影响。
 */
export function useWorkspaceNavGroups(): WorkspaceNavGroups {
  const { t } = useTranslation()
  const userRole = useAuthStore((state) => state.auth.user?.role)
  const isGuest = useAuthStore((state) => !state.auth.user)
  const sidebarData = useSidebarData()
  const configFilteredNavGroups = useSidebarConfig(sidebarData.navGroups)

  return useMemo(() => {
    const role = userRole ?? 0
    const userGroups = filterNavGroupsByRole(configFilteredNavGroups, role)
    const adminGroups =
      !isGuest && canUseAdminWorkspace(role)
        ? filterNavGroupsByRole(
            getWorkspaceNavGroups(WORKSPACE_IDS.SYSTEM_SETTINGS, t) ?? [],
            role
          )
        : []
    return {
      user: isGuest ? filterNavGroupsForGuest(userGroups) : userGroups,
      admin: adminGroups,
    }
  }, [configFilteredNavGroups, userRole, isGuest, t])
}

/**
 * 当前工作区的导航分组（侧栏用）。工作区由 useActiveWorkspaceId 判定。
 */
export function useVisibleNavGroups(): NavGroup[] {
  const groups = useWorkspaceNavGroups()
  const activeWorkspaceId = useActiveWorkspaceId()
  return activeWorkspaceId === WORKSPACE_IDS.SYSTEM_SETTINGS
    ? groups.admin
    : groups.user
}
