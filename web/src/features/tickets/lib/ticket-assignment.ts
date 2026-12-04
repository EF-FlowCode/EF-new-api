import type { Ticket, TicketStaffUser } from '../types'
import { isTicketAdminRole } from './ticket-scope'

/**
 * eflow: 工单指派的纯逻辑，对应后端 PUT /api/ticket/admin/:id/assign 的权限规则
 * （controller/ticket.go AssignTicket）：
 * - 管理员及以上：可以指派给任何启用的客服 / 财务 / 管理员，也可以取消指派（assignee_id=0）。
 * - 客服 / 财务：只能操作自己名下的工单，或自己负责类型里未指派的工单；
 *   可以认领给自己，不能取消指派。后端还允许转派给同一条分配规则里的同事，
 *   但这个范围只存在于超管才能读的系统设置里，页面拿不到，所以这里不提供转派。
 */

/** 工单当前负责人的用户 ID；未指派、缺省或脏数据一律为 0 */
export function getTicketAssigneeId(
  ticket: Pick<Ticket, 'assignee_id'>
): number {
  const id = Number(ticket.assignee_id ?? 0)
  return Number.isInteger(id) && id > 0 ? id : 0
}

/** 负责人列表按 ID 建索引，列表每行查名字时不用再请求 */
export function indexTicketStaff(
  staff: readonly TicketStaffUser[]
): Map<number, TicketStaffUser> {
  const index = new Map<number, TicketStaffUser>()
  for (const user of staff) index.set(user.id, user)
  return index
}

/** 负责人显示名：有显示名用显示名，否则用用户名，都没有时用 #ID */
export function getStaffDisplayName(staff: TicketStaffUser): string {
  return staff.display_name?.trim() || staff.username?.trim() || `#${staff.id}`
}

/**
 * 负责人 ID → 显示名。未指派返回 null（由界面显示「未指派」）；
 * 负责人不在列表里（账号已被禁用或降为普通用户，或列表还没加载到）时显示 #ID。
 */
export function getAssigneeName(
  assigneeId: number,
  staffById: ReadonlyMap<number, TicketStaffUser>
): string | null {
  if (assigneeId <= 0) return null
  const staff = staffById.get(assigneeId)
  return staff ? getStaffDisplayName(staff) : `#${assigneeId}`
}

export type TicketAssignPermissions = {
  /** 「认领」：把未指派的工单指派给自己 */
  canClaim: boolean
  /** 「指派 / 转派」：从负责人列表里任选一人 */
  canAssign: boolean
  /** 「取消指派」：放回待认领 */
  canUnassign: boolean
}

/** 当前用户对一张工单能做哪些指派操作；只列后端一定会放行的 */
export function getTicketAssignPermissions(input: {
  role: number | undefined
  currentUserId: number | undefined
  assigneeId: number
}): TicketAssignPermissions {
  const { role, currentUserId, assigneeId } = input
  const signedIn = (currentUserId ?? 0) > 0
  const isAdmin = signedIn && isTicketAdminRole(role)
  return {
    canClaim: signedIn && assigneeId === 0,
    canAssign: isAdmin,
    canUnassign: isAdmin && assigneeId !== 0,
  }
}

export function hasTicketAssignAction(
  permissions: TicketAssignPermissions
): boolean {
  return (
    permissions.canClaim || permissions.canAssign || permissions.canUnassign
  )
}
