import { ROLE } from '@/lib/roles'

/**
 * eflow: 管理端工单列表「范围」视图的纯逻辑，对应后端 GET /api/ticket/admin 的 scope 参数。
 *
 * 后端规则（controller/ticket.go GetAllTickets）：
 * - 管理员及以上：不传 = 全部工单；mine = 指派给自己的；unassigned = 全部未指派的。
 * - 客服 / 财务：不传或 mine = 指派给自己的；unassigned = 自己所在分配规则对应类型的未指派工单；
 *   没有「全部」视角。
 * 其它取值后端一律按「不传」处理。
 */

/** 后端认识的 scope 取值，也是写进 URL 的取值 */
export const TICKET_SCOPE_PARAMS = ['mine', 'unassigned'] as const

export type TicketScopeParam = (typeof TICKET_SCOPE_PARAMS)[number]

/** 页面上的范围视图 */
export type TicketScopeView = 'all' | TicketScopeParam

const ADMIN_SCOPE_VIEWS: readonly TicketScopeView[] = [
  'all',
  'mine',
  'unassigned',
]
const STAFF_SCOPE_VIEWS: readonly TicketScopeView[] = ['mine', 'unassigned']

/** 管理员及以上：能看全部工单、能把工单指派给任何人 */
export function isTicketAdminRole(role: number | undefined): boolean {
  return (role ?? 0) >= ROLE.ADMIN
}

/** 各角色能用的范围视图，按标签页的显示顺序 */
export function ticketScopeViewsForRole(
  role: number | undefined
): readonly TicketScopeView[] {
  return isTicketAdminRole(role) ? ADMIN_SCOPE_VIEWS : STAFF_SCOPE_VIEWS
}

/**
 * 各角色的默认视图（URL 不带 scope 时）：管理员看「全部」；客服 / 财务看「待认领」，
 * 一打开就能看到还没人接的新工单，自己名下的切到「指派给我的」。
 */
export function defaultTicketScopeView(
  role: number | undefined
): TicketScopeView {
  return isTicketAdminRole(role) ? 'all' : 'unassigned'
}

export function toTicketScopeParam(
  value: unknown
): TicketScopeParam | undefined {
  return TICKET_SCOPE_PARAMS.find((scope) => scope === value)
}

/** URL 里的 scope → 当前视图；没有或不认识时落到该角色的默认视图 */
export function resolveTicketScopeView(
  scope: unknown,
  role: number | undefined
): TicketScopeView {
  const views = ticketScopeViewsForRole(role)
  const param = toTicketScopeParam(scope)
  return param && views.includes(param) ? param : defaultTicketScopeView(role)
}

/** 视图 → 写进 URL 的 scope。角色的默认视图不写，链接保持干净。 */
export function ticketScopeParamForView(
  view: TicketScopeView,
  role: number | undefined
): TicketScopeParam | undefined {
  const views = ticketScopeViewsForRole(role)
  if (
    view === 'all' ||
    view === defaultTicketScopeView(role) ||
    !views.includes(view)
  ) {
    return undefined
  }
  return view
}

/**
 * 视图 → 发给后端的 scope。和 URL 不同，这里总是写明：后端不带 scope 时给客服 / 财务的是
 * 「指派给我的」，与前端的默认视图不一样，省略就会查错。只有「全部」不带参数。
 */
export function ticketScopeRequestParam(
  view: TicketScopeView
): TicketScopeParam | undefined {
  return view === 'all' ? undefined : view
}
