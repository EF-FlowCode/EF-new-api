import { ROLE } from '@/lib/roles'

// eflow: 侧栏工作区判定（纯函数，无 React / 无浏览器依赖，便于单测）。
//
// 2026-12-19 管理后台重设计后：管理端全部在
// /admin/* 下，用户端是其余路径。数据看板、日志、充值记录、分组监控这些原来“两边共用、
// 沿用上次工作区”的页面，管理端已有自己的 /admin/* 入口，所以不再按记录判定：
//   - /admin/* → 管理工作区（客服起）
//   - 其余 → 默认（用户）工作区
// 旧的管理端路径（/channels、/system-settings/* 等）只做跳转，跳转前也按管理端处理。

export const WORKSPACE_IDS = {
  SYSTEM_SETTINGS: 'system-settings',
  DEFAULT: 'default',
} as const

export type WorkspaceId = (typeof WORKSPACE_IDS)[keyof typeof WORKSPACE_IDS]

export type PathScope = 'admin' | 'user'

/** 管理端路径：/admin/*，以及只做跳转的旧管理端路径。 */
const ADMIN_ONLY_PATH =
  /^\/(admin|system-settings|channels|models|users|redemption-codes|invitation-codes|admin-tickets|risk-center|usage-refunds)(\/|$)/

export function isWorkspaceId(value: unknown): value is WorkspaceId {
  return (
    value === WORKSPACE_IDS.SYSTEM_SETTINGS || value === WORKSPACE_IDS.DEFAULT
  )
}

/** 客服（SUPPORT）起才有管理工作区。 */
export function canUseAdminWorkspace(role: number): boolean {
  return role >= ROLE.SUPPORT
}

/** 路由守卫用：不看角色，只判断这个路径是不是管理端。 */
export function isAdminOnlyPath(pathname: string): boolean {
  return ADMIN_ONLY_PATH.test(pathname)
}

export function classifyPath(pathname: string): PathScope {
  return isAdminOnlyPath(pathname) ? 'admin' : 'user'
}

/** 当前应该显示哪个工作区的侧栏。 */
export function resolveWorkspaceId({
  pathname,
  role,
}: {
  pathname: string
  role: number
}): WorkspaceId {
  if (!canUseAdminWorkspace(role)) return WORKSPACE_IDS.DEFAULT
  return classifyPath(pathname) === 'admin'
    ? WORKSPACE_IDS.SYSTEM_SETTINGS
    : WORKSPACE_IDS.DEFAULT
}
