import { ROLE } from '@/lib/roles'

// eflow: 侧栏工作区判定（纯函数，无 React / 无浏览器依赖，便于单测）。
//
// 管理员每天看的使用日志、审计日志、充值订单、数据看板、分组监控，路由是用户端和
// 管理端共用的（各 feature 用 getRouteApi 写死了路由 id，不能另起别名路由）。所以
// 工作区不能只按路径判定，共用路径要沿用“上一次所在的工作区”：
//   - 只属于管理端的路径 → 管理工作区
//   - 只属于用户端的路径 → 默认工作区
//   - 共用路径 → 沿用记住的工作区；没有记录时按默认工作区
//   - 没有管理权限的用户（role < SUPPORT）永远是默认工作区
// 记住的工作区存在 workspace-memory.ts（内存 + sessionStorage）。

export const WORKSPACE_IDS = {
  SYSTEM_SETTINGS: 'system-settings',
  DEFAULT: 'default',
} as const

export type WorkspaceId = (typeof WORKSPACE_IDS)[keyof typeof WORKSPACE_IDS]

export type PathScope = 'admin' | 'shared' | 'user'

/** 只属于管理端的路径：运营页 + 全部 system-settings/*。 */
const ADMIN_ONLY_PATH =
  /^\/(system-settings|channels|models|users|redemption-codes|invitation-codes|admin-tickets|risk-center|usage-refunds)(\/|$)/

/**
 * 用户端与管理端共用的页面。minRole 是这个页面开始显示全站数据的最低角色（与页面
 * 自身的 useIsAdmin / useIsStaff 判定一致）：角色不够的人在这里只看得到自己的数据，
 * 对他来说这就是一个普通的用户端页面。
 */
const SHARED_PATHS: ReadonlyArray<{ pattern: RegExp; minRole: number }> = [
  { pattern: /^\/dashboard(\/|$)/, minRole: ROLE.ADMIN },
  { pattern: /^\/usage-logs(\/|$)/, minRole: ROLE.ADMIN },
  { pattern: /^\/audit-logs(\/|$)/, minRole: ROLE.ADMIN },
  { pattern: /^\/group-monitoring(\/|$)/, minRole: ROLE.ADMIN },
  { pattern: /^\/topup-history(\/|$)/, minRole: ROLE.SUPPORT },
]

export function isWorkspaceId(value: unknown): value is WorkspaceId {
  return (
    value === WORKSPACE_IDS.SYSTEM_SETTINGS || value === WORKSPACE_IDS.DEFAULT
  )
}

/** 客服（SUPPORT）起才有管理工作区。 */
export function canUseAdminWorkspace(role: number): boolean {
  return role >= ROLE.SUPPORT
}

/** 路由守卫用：不看角色，只判断这个路径是不是管理端专属。 */
export function isAdminOnlyPath(pathname: string): boolean {
  return ADMIN_ONLY_PATH.test(pathname)
}

/** 共用页面对管理端开放的最低角色；不是共用页面时返回 undefined。 */
export function getSharedPathMinRole(pathname: string): number | undefined {
  return SHARED_PATHS.find((entry) => entry.pattern.test(pathname))?.minRole
}

export function classifyPath(pathname: string, role: number): PathScope {
  if (isAdminOnlyPath(pathname)) return 'admin'
  const sharedMinRole = getSharedPathMinRole(pathname)
  return sharedMinRole !== undefined && role >= sharedMinRole
    ? 'shared'
    : 'user'
}

type WorkspaceResolutionInput = {
  pathname: string
  role: number
  /** 上一次所在的工作区；从没记录过时为 null */
  remembered: WorkspaceId | null
}

/** 当前应该显示哪个工作区的侧栏。 */
export function resolveWorkspaceId({
  pathname,
  role,
  remembered,
}: WorkspaceResolutionInput): WorkspaceId {
  if (!canUseAdminWorkspace(role)) return WORKSPACE_IDS.DEFAULT
  const scope = classifyPath(pathname, role)
  if (scope === 'admin') return WORKSPACE_IDS.SYSTEM_SETTINGS
  if (scope === 'shared' && remembered === WORKSPACE_IDS.SYSTEM_SETTINGS) {
    return WORKSPACE_IDS.SYSTEM_SETTINGS
  }
  return WORKSPACE_IDS.DEFAULT
}

/**
 * 路径变化后应该记住哪个工作区：进了管理端专属页记管理工作区，进了用户端专属页记
 * 默认工作区，共用页面不改记录。没有管理权限的用户不写记录。
 */
export function nextRememberedWorkspace({
  pathname,
  role,
  remembered,
}: WorkspaceResolutionInput): WorkspaceId | null {
  if (!canUseAdminWorkspace(role)) return remembered
  const scope = classifyPath(pathname, role)
  if (scope === 'shared') return remembered
  return scope === 'admin'
    ? WORKSPACE_IDS.SYSTEM_SETTINGS
    : WORKSPACE_IDS.DEFAULT
}
