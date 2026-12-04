import z from 'zod'
import type { TicketSortField } from '../api'
import { TICKET_STATUS, type TicketStatus, type TicketType } from '../types'
import {
  TICKET_SCOPE_PARAMS,
  toTicketScopeParam,
  type TicketScopeParam,
} from './ticket-scope'

/**
 * eflow: 工单列表视图（筛选 / 排序 / 每页条数）的纯逻辑：
 * URL 参数的校验、URL 与 localStorage「上次视图」之间的互转。
 * 不依赖 React，便于用 node:test 直接覆盖。
 */

export const TICKET_LIST_QUERY_KEY = ['tickets', 'list'] as const

export const TICKET_LIST_PAGE_SIZES = [10, 20, 50, 100] as const
export const TICKET_LIST_DEFAULT_PAGE_SIZE = 10

/** 可排序列，与后端 resolveTicketOrder 白名单一一对应 */
export const TICKET_SORT_FIELDS = [
  'id',
  'created_time',
  'updated_time',
  'status',
  'priority',
] as const satisfies readonly TicketSortField[]

export const TICKET_TYPE_VALUES = [
  'general',
  'refund',
  'invoice',
] as const satisfies readonly TicketType[]

/** URL 里的状态用可读的词，发给后端时再换成数字 */
export const TICKET_STATUS_TOKENS = [
  'pending',
  'in_progress',
  'resolved',
  'closed',
] as const

export type TicketStatusToken = (typeof TICKET_STATUS_TOKENS)[number]

const STATUS_BY_TOKEN: Record<TicketStatusToken, TicketStatus> = {
  pending: TICKET_STATUS.PENDING,
  in_progress: TICKET_STATUS.IN_PROGRESS,
  resolved: TICKET_STATUS.RESOLVED,
  closed: TICKET_STATUS.CLOSED,
}

export function ticketStatusFromToken(
  token: unknown
): TicketStatus | undefined {
  return typeof token === 'string' && Object.hasOwn(STATUS_BY_TOKEN, token)
    ? STATUS_BY_TOKEN[token as TicketStatusToken]
    : undefined
}

export function ticketStatusToToken(
  status: unknown
): TicketStatusToken | undefined {
  return TICKET_STATUS_TOKENS.find((token) => STATUS_BY_TOKEN[token] === status)
}

export function toTicketSortField(value: unknown): TicketSortField | undefined {
  return TICKET_SORT_FIELDS.find((field) => field === value)
}

function toTicketType(value: unknown): TicketType | undefined {
  return TICKET_TYPE_VALUES.find((type) => type === value)
}

/** 用户端工单列表的 URL 参数 */
export const ticketListSearchSchema = z.object({
  page: z.number().int().positive().optional().catch(1),
  pageSize: z
    .number()
    .int()
    .positive()
    .optional()
    .catch(TICKET_LIST_DEFAULT_PAGE_SIZE),
  status: z.enum(TICKET_STATUS_TOKENS).optional().catch(undefined),
  type: z.enum(TICKET_TYPE_VALUES).optional().catch(undefined),
  sort: z.enum(TICKET_SORT_FIELDS).optional().catch(undefined),
  order: z.enum(['asc', 'desc']).optional().catch(undefined),
})

/**
 * 管理端多三个参数：
 * - companyName：按发票抬头（公司名称）搜索；
 * - keyword：按工单号 / 主题 / 提交用户名搜索。手写的 ?keyword=123 会被路由解析成数字，
 *   按工单号搜索又是常见用法，所以数字也接受并转成字符串；
 * - scope：范围视图，不带时按角色走默认（管理员看全部，客服 / 财务看待认领）。
 */
export const adminTicketListSearchSchema = ticketListSearchSchema.extend({
  companyName: z.string().max(255).optional().catch(undefined),
  keyword: z
    .union([z.string(), z.number()])
    .transform(String)
    .optional()
    .catch(undefined),
  scope: z.enum(TICKET_SCOPE_PARAMS).optional().catch(undefined),
})

/** 所有「列表参数」：URL 里一个都没有时才恢复上次视图 */
const LIST_SEARCH_KEYS = [
  'page',
  'pageSize',
  'status',
  'type',
  'sort',
  'order',
  'companyName',
  'keyword',
  'scope',
] as const

type SearchRecord = Record<string, unknown>

/**
 * 存在 localStorage 里的上次视图。字段沿用迁移前的 v1 结构，老用户已存的偏好继续有效；
 * scope 是后加的，旧数据里没有时按 null（角色的默认范围）处理。
 * 页码、公司名称搜索和关键字搜索不记。
 */
export type TicketListPrefs = {
  pageSize: number
  statusFilter: 'all' | TicketStatus
  typeFilter: 'all' | TicketType
  sortField: TicketSortField | null
  sortDir: 'asc' | 'desc'
  /** 管理端的范围视图；null 表示角色的默认范围，用户端恒为 null */
  scope: TicketScopeParam | null
}

export const DEFAULT_TICKET_LIST_PREFS: TicketListPrefs = {
  pageSize: TICKET_LIST_DEFAULT_PAGE_SIZE,
  statusFilter: 'all',
  typeFilter: 'all',
  sortField: null,
  sortDir: 'desc',
  scope: null,
}

const PREFS_VERSION = 1

/** 用户端与管理端各记各的 */
export function ticketListPrefsKey(admin: boolean): string {
  const scope = admin ? '/admin-tickets' : '/tickets'
  return `eflow:ticket-list-prefs:v${PREFS_VERSION}:${scope}`
}

/** 逐字段校验，脏数据 / 旧结构一律回退默认，绝不把非法值写进 URL 或发给后端 */
export function sanitizeTicketListPrefs(raw: unknown): TicketListPrefs {
  const out: TicketListPrefs = { ...DEFAULT_TICKET_LIST_PREFS }
  if (!raw || typeof raw !== 'object') return out
  const prefs = raw as Record<string, unknown>

  const pageSize = TICKET_LIST_PAGE_SIZES.find(
    (size) => size === prefs.pageSize
  )
  if (pageSize !== undefined) out.pageSize = pageSize
  if (ticketStatusToToken(prefs.statusFilter) !== undefined) {
    out.statusFilter = prefs.statusFilter as TicketStatus
  }
  out.typeFilter = toTicketType(prefs.typeFilter) ?? 'all'
  out.sortField = toTicketSortField(prefs.sortField) ?? null
  if (prefs.sortDir === 'asc' || prefs.sortDir === 'desc') {
    out.sortDir = prefs.sortDir
  }
  out.scope = toTicketScopeParam(prefs.scope) ?? null
  return out
}

/** localStorage 原始字符串 → 上次视图；没存过或内容损坏时返回 null */
export function parseTicketListPrefs(
  raw: string | null | undefined
): TicketListPrefs | null {
  if (!raw) return null
  try {
    const parsed: unknown = JSON.parse(raw)
    if (!parsed || typeof parsed !== 'object') return null
    return sanitizeTicketListPrefs(parsed)
  } catch {
    return null
  }
}

/** 当前 URL 参数 → 要记住的视图 */
export function ticketListPrefsFromSearch(
  search: SearchRecord
): TicketListPrefs {
  const sortField = toTicketSortField(search.sort) ?? null
  return sanitizeTicketListPrefs({
    pageSize: search.pageSize,
    statusFilter: ticketStatusFromToken(search.status) ?? 'all',
    typeFilter: search.type,
    sortField,
    // 与骨架读 URL 排序的规则一致：有排序列时，order 不是 asc 就算倒序
    sortDir: sortField && search.order === 'asc' ? 'asc' : 'desc',
    scope: search.scope,
  })
}

/** 上次视图 → URL 参数；等于默认值的写成 undefined（不出现在 URL 里） */
export function ticketListPrefsToSearch(prefs: TicketListPrefs): SearchRecord {
  return {
    pageSize:
      prefs.pageSize === TICKET_LIST_DEFAULT_PAGE_SIZE
        ? undefined
        : prefs.pageSize,
    status: ticketStatusToToken(prefs.statusFilter),
    type: prefs.typeFilter === 'all' ? undefined : prefs.typeFilter,
    sort: prefs.sortField ?? undefined,
    order: prefs.sortField ? prefs.sortDir : undefined,
    scope: prefs.scope ?? undefined,
  }
}

function isEmptySearchValue(value: unknown): boolean {
  return value === undefined || value === null || value === ''
}

export function hasTicketListSearchParams(search: SearchRecord): boolean {
  return LIST_SEARCH_KEYS.some((key) => !isEmptySearchValue(search[key]))
}

/**
 * 进入页面时要不要把上次视图写进 URL：
 * URL 里已有任何列表参数（别人分享的链接、刷新）就以 URL 为准，返回 null；
 * 没存过、或上次视图就是默认视图时也返回 null。
 */
export function getTicketListRestorePatch(
  search: SearchRecord,
  prefs: TicketListPrefs | null
): SearchRecord | null {
  if (!prefs || hasTicketListSearchParams(search)) return null
  const patch = ticketListPrefsToSearch(prefs)
  return hasTicketListSearchParams(patch) ? patch : null
}
