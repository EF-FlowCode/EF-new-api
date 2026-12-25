import { INVITATION_CODE_STATUS, type InvitationCode } from './types'

/** 管理端列表的查询 key 前缀；写操作成功后按它让列表重新取数 */
export const INVITATION_CODES_QUERY_KEY = ['invitation-codes'] as const

/** 用户端「我的邀请码」（列表 + 额度）的查询 key 前缀 */
export const MY_INVITATION_CODES_QUERY_KEY = ['my-invitation-codes'] as const

export type InvitationCodeState =
  | 'active'
  | 'disabled'
  | 'expired'
  | 'exhausted'

export function isInvitationCodeExpired(record: InvitationCode): boolean {
  return (
    record.expired_time !== 0 &&
    record.expired_time < Math.floor(Date.now() / 1000)
  )
}

export function isInvitationCodeExhausted(record: InvitationCode): boolean {
  return record.max_uses > 0 && record.used_count >= record.max_uses
}

/**
 * 一个码同时命中多种失效原因时显示哪一个。
 * 管理端列表先看「已禁用」，用户侧「我的邀请码」先看「已用完 / 已过期」；
 * 两边原本就不一样，这里照旧，不擅自统一。
 */
export function getInvitationCodeState(
  record: InvitationCode,
  priority: 'disabled-first' | 'disabled-last'
): InvitationCodeState {
  const disabled = record.status === INVITATION_CODE_STATUS.DISABLED
  if (priority === 'disabled-first') {
    if (disabled) return 'disabled'
    if (isInvitationCodeExpired(record)) return 'expired'
    if (isInvitationCodeExhausted(record)) return 'exhausted'
    return 'active'
  }
  if (isInvitationCodeExhausted(record)) return 'exhausted'
  if (isInvitationCodeExpired(record)) return 'expired'
  return record.status === INVITATION_CODE_STATUS.ENABLED
    ? 'active'
    : 'disabled'
}
