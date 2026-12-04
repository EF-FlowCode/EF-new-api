// 拆出来满足 react-refresh/only-export-components——shared.tsx 只导出组件，
// 这边放常量和纯工具函数。
import { USER_STATUS } from '@/features/users/constants'
import type { EnforcementCounter, RiskSubject } from '../types'

export const RISK_METRIC_DEFINITIONS: Array<{
  label: string
  value: string
  scopes: Array<'token' | 'user' | 'ip'>
}> = [
  {
    label: 'Distinct IPs (10m)',
    value: 'distinct_ip_10m',
    scopes: ['token', 'user'],
  },
  {
    label: 'Distinct IPs (1h)',
    value: 'distinct_ip_1h',
    scopes: ['token', 'user'],
  },
  { label: 'Distinct UAs (10m)', value: 'distinct_ua_10m', scopes: ['token'] },
  {
    label: 'Tokens per IP (10m)',
    value: 'tokens_per_ip_10m',
    scopes: ['token'],
  },
  {
    label: 'Requests (1m)',
    value: 'request_count_1m',
    scopes: ['token', 'user'],
  },
  {
    label: 'Requests (10m)',
    value: 'request_count_10m',
    scopes: ['token', 'user'],
  },
  {
    label: 'In-flight (now)',
    value: 'inflight_now',
    scopes: ['token', 'user'],
  },
  {
    label: 'Rule hits (24h)',
    value: 'rule_hit_count_24h',
    scopes: ['token', 'user'],
  },
  { label: 'Risk score', value: 'risk_score', scopes: ['token', 'user'] },
]

export const RISK_OP_OPTIONS = ['>=', '>', '<=', '<', '==', '!='] as const

export function metricOptionsForScope(scope: 'token' | 'user' | 'ip') {
  return RISK_METRIC_DEFINITIONS.filter((m) => m.scopes.includes(scope))
}

export function metricLabel(value: string): string {
  return RISK_METRIC_DEFINITIONS.find((m) => m.value === value)?.label || value
}

/** 作用域 / 主体类型的 i18n key（token 即用户的 API 密钥） */
export function riskScopeLabel(scope: string): string {
  if (scope === 'user') return 'User'
  if (scope === 'ip') return 'IP'
  return 'API key'
}

/**
 * 主体能否解封：必须正处于封禁状态，并且带分组。
 * 后端按（主体，分组）清除封禁、分组必填，分组为空的旧数据无法经该接口解封。
 */
export function canUnblockSubject(subject: RiskSubject): boolean {
  return subject.status === 'blocked' && Boolean(subject.group?.trim())
}

/**
 * 用户当前是否处于执行层的自动封禁：账号被禁用，并且禁用来自自动封禁。
 * 管理员手动禁用的账号（没有自动封禁时间）不算，按这里的“解除封禁”会把它误启用。
 */
export function isEnforcementBanned(counter: EnforcementCounter): boolean {
  return (
    counter.status === USER_STATUS.DISABLED &&
    (counter.enforcement_auto_banned_at ?? 0) > 0
  )
}
