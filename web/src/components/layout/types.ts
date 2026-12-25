import { type LinkProps } from '@tanstack/react-router'

/**
 * Workspace type
 * Used for top switcher to display different workspaces
 */
export type Workspace = {
  id: string
  name: string
  logo: React.ElementType
  plan: string
}

/**
 * Base navigation item type
 */
type BaseNavItem = {
  title: string
  badge?: string
  icon?: React.ElementType
  activeUrls?: (LinkProps['to'] | (string & {}))[]
  configUrls?: (LinkProps['to'] | (string & {}))[]
  // eflow: 外链项（如文档站）— 渲染为 <a target=_blank>，不走 TanStack <Link>
  external?: boolean
  // eflow: 该 item 的最低 ROLE 门槛（如 ROLE.SUPPORT / ROLE.ADMIN / ROLE.SUPER_ADMIN）。
  // app-sidebar 会按当前用户 role 过滤。未设置表示对登录用户都可见。
  // 原本 admin 组按 group.id === 'admin' 硬编码过滤，现在散到各 item，更通用。
  minRole?: number
  /** eflow: 路径以此开头即高亮（管理端对象的所有子页，如 /admin/tickets/12） */
  activePrefix?: string
  /** eflow: 侧栏待办数的 key（管理端对象 id），数量来自 /api/admin/todo */
  badgeKey?: string
}

/**
 * Navigation link type - single link item
 */
export type NavLink = BaseNavItem & {
  url: LinkProps['to'] | (string & {})
  // eflow: 这个入口固定带的查询参数（如用户工作区的审计日志固定 scope=self）。
  // 只影响跳转，不参与高亮判断（高亮只看路径）。
  search?: Record<string, string | number | boolean>
  items?: never
  type?: never
}

/**
 * Navigation collapsible type - collapsible navigation with sub-items
 */
export type NavCollapsible = BaseNavItem & {
  items: (BaseNavItem & { url: LinkProps['to'] | (string & {}) })[]
  url?: never
  type?: never
}

/**
 * Dynamic chat presets type - dynamically loaded chat preset list from API
 */
export type NavChatPresets = BaseNavItem & {
  type: 'chat-presets'
  url?: never
  items?: never
}

/**
 * Navigation item union type
 */
export type NavItem = NavCollapsible | NavLink | NavChatPresets

/**
 * Navigation group type - a group of navigation items in sidebar
 */
export type NavGroup = {
  id?: string
  title: string
  items: NavItem[]
  /**
   * eflow: 渲染在侧栏底部（与「公告」并排的按钮），不放进可滚动的菜单列表。
   * 用于单个常用入口（管理端的「设置」），手机上不会被底部区域挤到看不见。
   * 控制台搜索（Ctrl K）照常列出。
   */
  footer?: boolean
}

/**
 * Sidebar data type
 */
export type SidebarData = {
  workspaces: Workspace[]
  navGroups: NavGroup[]
}

/**
 * Top navigation link type
 */
export type TopNavLink = {
  title: string
  href: string
  isActive?: boolean
  disabled?: boolean
  external?: boolean
}
