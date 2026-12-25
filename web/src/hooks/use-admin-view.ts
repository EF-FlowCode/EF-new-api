import { useActiveWorkspaceId } from '@/hooks/use-active-workspace'
import { useIsAdmin, useIsStaff } from '@/hooks/use-admin'
import { WORKSPACE_IDS } from '@/components/layout/lib/workspace-resolution'

/**
 * eflow: 两端共用的组件用它决定「全站视图还是只看自己」。
 * 只有在管理端页面（/admin/*）且角色够时才是全站视图；管理员打开用户端页面也只看自己的数据。
 */
export function useAdminView(): boolean {
  const isAdmin = useIsAdmin()
  return useActiveWorkspaceId() === WORKSPACE_IDS.SYSTEM_SETTINGS && isAdmin
}

/** 同上，客服（role ≥ SUPPORT）也算，用于只读的全站列表。 */
export function useStaffView(): boolean {
  const isStaff = useIsStaff()
  return useActiveWorkspaceId() === WORKSPACE_IDS.SYSTEM_SETTINGS && isStaff
}
