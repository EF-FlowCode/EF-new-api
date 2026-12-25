import type { GroupHistory, GroupSummary, MonitoringModel } from '../types'
import { rateLevel, type RateLevel } from './model-performance.ts'

// eflow: 分组监控页的纯逻辑：状态判定、汇总、排序、搜索、默认展开、时间线续接。

export type GroupSortMode = 'status' | 'name' | 'availability'

const LEVEL_ORDER: Record<RateLevel, number> = {
  outage: 0,
  severe: 1,
  partial: 2,
  mild: 3,
  healthy: 4,
  none: 5,
}

export function groupAvailability(group: GroupSummary): number | null {
  const rate = group.availability_rate
  return rate != null && Number.isFinite(rate) && rate >= 0 ? rate : null
}

/**
 * 分组当前状态。没有请求样本时是 none（无数据），不算异常；
 * 有样本但所有渠道最近一次统计都失败（后端 is_online=false）时直接算故障。
 */
export function groupLevel(group: GroupSummary): RateLevel {
  const rate = groupAvailability(group)
  if (rate == null) return 'none'
  const online = group.is_online ?? (group.online_channels ?? 0) > 0
  return online ? rateLevel(rate) : 'outage'
}

export function isAbnormalGroup(group: GroupSummary): boolean {
  return ['partial', 'severe', 'outage'].includes(groupLevel(group))
}

export function summarizeGroups(groups: readonly GroupSummary[]) {
  const rates = groups
    .map(groupAvailability)
    .filter((rate): rate is number => rate != null)
  const abnormal = groups.filter(isAbnormalGroup).length
  return {
    abnormal,
    normal: rates.length - abnormal,
    noData: groups.length - rates.length,
    average:
      rates.length > 0
        ? rates.reduce((sum, rate) => sum + rate, 0) / rates.length
        : null,
  }
}

function compareNames(a: string, b: string): number {
  return a.localeCompare(b, undefined, { numeric: true })
}

/** 无数据的分组始终排在有数据的后面，避免被当成最差的一批 */
export function compareGroups(
  a: GroupSummary,
  b: GroupSummary,
  mode: GroupSortMode
): number {
  const byName = compareNames(a.group_name, b.group_name)
  if (mode === 'name') return byName
  const byRate =
    (groupAvailability(a) ?? Infinity) === (groupAvailability(b) ?? Infinity)
      ? 0
      : (groupAvailability(a) ?? Infinity) - (groupAvailability(b) ?? Infinity)
  if (mode === 'availability') return byRate || byName
  return (
    LEVEL_ORDER[groupLevel(a)] - LEVEL_ORDER[groupLevel(b)] || byRate || byName
  )
}

/** 可用率低于 95% 的模型排最前（最差的在上），其余按名称 */
export function sortModels(
  models: readonly MonitoringModel[]
): MonitoringModel[] {
  const rank = (model: MonitoringModel) =>
    model.success_rate < 95 ? model.success_rate : Infinity
  return [...models].sort((a, b) => {
    const ra = rank(a)
    const rb = rank(b)
    return ra === rb ? compareNames(a.model_name, b.model_name) : ra - rb
  })
}

export type GroupMatch = {
  group: GroupSummary
  /** 要显示的模型；undefined 表示模型数据还没有加载到 */
  models: MonitoringModel[] | undefined
  modelTotal: number
  /** 关键字命中了模型名，需要展开给用户看 */
  modelHit: boolean
}

/**
 * 搜索同时匹配分组名和模型名。分组名命中时显示它的全部模型，
 * 只有模型命中时只显示命中的模型。
 */
export function matchGroups(
  groups: readonly GroupSummary[],
  modelsByGroup: Readonly<Record<string, MonitoringModel[]>> | undefined,
  keyword: string
): GroupMatch[] {
  const needle = keyword.trim().toLowerCase()
  const result: GroupMatch[] = []
  for (const group of groups) {
    const all = modelsByGroup
      ? (modelsByGroup[group.group_name] ?? [])
      : undefined
    const modelTotal = all?.length ?? 0
    if (!needle) {
      result.push({ group, models: all, modelTotal, modelHit: false })
      continue
    }
    const hits = (all ?? []).filter((model) =>
      model.model_name.toLowerCase().includes(needle)
    )
    const groupHit = group.group_name.toLowerCase().includes(needle)
    if (!groupHit && hits.length === 0) continue
    result.push({
      group,
      models: groupHit ? all : hits,
      modelTotal,
      modelHit: hits.length > 0,
    })
  }
  return result
}

/**
 * 默认展开的分组：异常的展开，之后恢复正常也不自动收起，
 * 避免用户正在看的内容因为轮询突然消失。没有变化时返回原对象。
 */
export function mergeAutoExpanded(
  previous: ReadonlySet<string>,
  groups: readonly GroupSummary[]
): ReadonlySet<string> {
  const added = groups.filter(
    (group) => isAbnormalGroup(group) && !previous.has(group.group_name)
  )
  if (added.length === 0) return previous
  return new Set([...previous, ...added.map((group) => group.group_name)])
}

export type GroupSection = {
  /** 空字符串表示未分类 */
  category: string
  items: GroupMatch[]
}

/** 按分类切块：先按 category_order，其余分类按字母，未分类最后 */
export function groupSections(
  matches: readonly GroupMatch[],
  categories: Readonly<Record<string, string>>,
  categoryOrder: readonly string[]
): GroupSection[] {
  const buckets = new Map<string, GroupMatch[]>()
  for (const match of matches) {
    const category = (categories[match.group.group_name] ?? '').trim()
    const bucket = buckets.get(category)
    if (bucket) bucket.push(match)
    else buckets.set(category, [match])
  }
  const configured = [...new Set(categoryOrder.map((name) => name.trim()))]
  const named = configured.filter((name) => name && buckets.has(name))
  const rest = [...buckets.keys()]
    .filter((name) => name && !named.includes(name))
    .sort((a, b) => a.localeCompare(b))
  const order = [...named, ...rest, ...(buckets.has('') ? [''] : [])]
  return order.map((category) => ({
    category,
    items: buckets.get(category) ?? [],
  }))
}

const MIN_HISTORY_POINTS = 60

/**
 * 把分组列表里的最新统计接到时间线末尾：后端每轮统计用同一份数值写列表和历史，
 * 轮询列表就能更新时间线，不必每分钟逐个分组重新请求历史。
 * 没有新统计时返回原对象；中间漏了统计（页面在后台停过）返回 null，由调用方重新请求。
 */
export function appendLatestSample(
  history: GroupHistory,
  group: GroupSummary
): GroupHistory | null {
  const updatedAt = group.updated_at
  if (!updatedAt) return history
  const last = history.history.at(-1)
  if (last) {
    if (updatedAt <= last.recorded_at) return history
    const step = history.intervalMinutes * 60
    if (updatedAt - last.recorded_at > step * 1.5) return null
  }
  const keep = Math.max(history.history.length, MIN_HISTORY_POINTS)
  return {
    ...history,
    history: [
      ...history.history,
      {
        recorded_at: updatedAt,
        availability_rate: group.availability_rate,
        cache_hit_rate: group.cache_hit_rate,
      },
    ].slice(-keep),
  }
}
