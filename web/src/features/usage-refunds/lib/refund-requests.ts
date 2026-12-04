// eflow: 批量返还页发给后端的请求参数拼装与校验，全部是纯函数，由测试逐字段锁住。
// 这是直接动用户余额的工具：字段名、类型、单位、空值发不发都不能随手改。
import { isAxiosError } from 'axios'
import { getRequestErrorMessage } from '@/lib/api'
import {
  manualRefundSelection,
  parseExcludeGroups,
  parseRequestIDs,
  refundFilter,
  type BillingAnomalyQuery,
  type RefundCandidate,
  type RefundCandidateQuery,
  type RefundSelection,
  type RefundView,
} from './refunds'

export type RefundMode = 'filters' | 'manual' | 'anomalies'

export type RefundRange = { start?: Date; end?: Date }

export type RefundFilterFields = {
  group: string
  channel: string
  username: string
  user_id: string
  model_name: string
  token_name: string
  request_id: string
  upstream_request_id: string
}

export type RefundFilterConditions = {
  range: RefundRange
  filter: RefundFilterFields
  lowOutput: boolean
  maxOutput: string
  excludeGroups: string
}

export type RefundManualFields = {
  user_id: string
  username: string
  model_name: string
  request_ids: string
}

export type BillingAnomalyConditions = {
  range: RefundRange
  anomaly: string
  user_id: string
  channel: string
  model_name: string
}

// Select value for "charged with at most 1 output token", sent as low_output.
export const ANOMALY_LOW_OUTPUT = 'low_output'

export const MAX_REFUND_RANGE_SECONDS = 31 * 86400

// 时间范围换成整秒时间戳。后端按 int64 解析，日期选择器的快捷范围会带 .999 毫秒，
// 所以向下取整到秒（与界面显示的秒一致）。
export function refundRangeTimestamps(range: RefundRange) {
  const startTimestamp = range.start
    ? Math.floor(range.start.getTime() / 1000)
    : NaN
  const endTimestamp = range.end ? Math.floor(range.end.getTime() / 1000) : NaN
  if (
    !Number.isFinite(startTimestamp) ||
    !Number.isFinite(endTimestamp) ||
    startTimestamp <= 0 ||
    endTimestamp < startTimestamp ||
    endTimestamp - startTimestamp > MAX_REFUND_RANGE_SECONDS
  )
    throw new Error('Invalid refund time range (maximum 31 days)')
  return { startTimestamp, endTimestamp }
}

// 空串表示不筛选；否则必须是十进制安全整数。
export function isFilterID(value: string) {
  return !value || (/^\d+$/.test(value) && Number.isSafeInteger(Number(value)))
}

export function isOutputTokenLimit(value: string) {
  const max = Number(value)
  return Number.isSafeInteger(max) && max >= 0 && value !== ''
}

// 按筛选条件返还：校验顺序与返回字段都与重构前一致。
export function buildRefundFilter(conditions: RefundFilterConditions) {
  const { filter } = conditions
  const max = Number(conditions.maxOutput)
  if (conditions.lowOutput && !isOutputTokenLimit(conditions.maxOutput))
    throw new Error('Invalid output token limit')
  const { startTimestamp, endTimestamp } = refundRangeTimestamps(
    conditions.range
  )
  for (const value of [filter.channel, filter.user_id]) {
    if (!isFilterID(value)) throw new Error('Invalid filter ID')
  }
  const excluded = parseExcludeGroups(conditions.excludeGroups)
  return {
    excluded,
    filter: {
      ...refundFilter(
        {
          ...filter,
          start_timestamp: startTimestamp,
          end_timestamp: endTimestamp,
          channel: Number(filter.channel),
          user_id: Number(filter.user_id),
        },
        conditions.lowOutput ? max : undefined
      ),
      upstream_request_id: filter.upstream_request_id,
      ...(excluded.length ? { exclude_groups: excluded } : {}),
    },
  }
}

export type RefundPreviewInput = {
  mode: RefundMode
  reason: string
  includeGone: boolean
  conditions: RefundFilterConditions
  candidates: RefundCandidate[]
  picks: Record<number, string>
  anomalyLogIDs: number[]
}

// 预览请求体。rememberExcludeGroups 只在筛选模式给出，调用方据此把排除分组记到本机。
export function buildPreviewSelection(input: RefundPreviewInput): {
  selection: RefundSelection
  rememberExcludeGroups?: string
} {
  const selection: RefundSelection = {
    reason: input.reason,
    include_client_gone: input.includeGone,
  }
  if (input.mode === 'filters') {
    const { filter, excluded } = buildRefundFilter(input.conditions)
    selection.filter = filter
    return { selection, rememberExcludeGroups: excluded.join(', ') }
  }
  if (input.mode === 'manual') {
    Object.assign(
      selection,
      manualRefundSelection(input.candidates, input.picks)
    )
    return { selection }
  }
  if (!input.anomalyLogIDs.length) throw new Error('Select at least one record')
  selection.log_ids = input.anomalyLogIDs
  return { selection }
}

// 手动返还：加载某个用户的消费日志作为候选项。
export function buildCandidateQuery(input: {
  range: RefundRange
  manual: RefundManualFields
  includeGone: boolean
}): RefundCandidateQuery {
  const { startTimestamp, endTimestamp } = refundRangeTimestamps(input.range)
  const userID = input.manual.user_id.trim()
  const username = input.manual.username.trim()
  if (!userID === !username)
    throw new Error('Enter either a user ID or a username')
  if (userID && !isFilterID(userID)) throw new Error('Invalid filter ID')
  const requestIDs = parseRequestIDs(input.manual.request_ids)
  return {
    ...(userID ? { user_id: Number(userID) } : { username }),
    start_timestamp: startTimestamp,
    end_timestamp: endTimestamp,
    model_name: input.manual.model_name.trim(),
    request_ids: requestIDs,
    include_client_gone: input.includeGone,
  }
}

// 异常计费审核查询。userID 由「按用户」视图下钻时覆盖表单值。
export function buildAnomalyQuery(
  conditions: BillingAnomalyConditions,
  overrideUserID?: string
): BillingAnomalyQuery {
  const { startTimestamp, endTimestamp } = refundRangeTimestamps(
    conditions.range
  )
  const userID = (overrideUserID ?? conditions.user_id).trim()
  for (const value of [userID, conditions.channel.trim()]) {
    if (!isFilterID(value)) throw new Error('Invalid filter ID')
  }
  const lowOutput = conditions.anomaly === ANOMALY_LOW_OUTPUT
  return {
    start_timestamp: startTimestamp,
    end_timestamp: endTimestamp,
    anomaly: lowOutput ? 0 : Number(conditions.anomaly),
    low_output: lowOutput,
    user_id: userID ? Number(userID) : undefined,
    channel: conditions.channel.trim() ? Number(conditions.channel) : undefined,
    model_name: conditions.model_name.trim(),
  }
}

// 返回待翻译的错误文案：HTTP 失败且响应里没有可读 message 时用兜底文案，
// 不把 "Request failed with status code 500" 这类底层信息给到运营。
export function refundErrorMessage(err: unknown, fallback: string) {
  const responseMessage = isAxiosError<{ message?: unknown }>(err)
    ? err.response?.data?.message
    : undefined
  return isAxiosError(err) &&
    (typeof responseMessage !== 'string' || !responseMessage)
    ? fallback
    : getRequestErrorMessage(err, fallback)
}

// 执行返还。HTTP 响应丢失时事务可能已经提交：先按批次 ID 查回同一批次，
// 确认已执行才算成功；仍是预览状态则把查回的批次交给 onStale 展示并抛出原始错误。
export async function executeRefundWithRecovery(
  view: RefundView,
  requests: {
    execute: (view: RefundView) => Promise<RefundView>
    get: (id: string) => Promise<RefundView>
  },
  onStale: (current: RefundView) => void
): Promise<RefundView> {
  try {
    return await requests.execute(view)
  } catch (err) {
    let current: RefundView
    try {
      current = await requests.get(view.id)
    } catch {
      throw err
    }
    if (current.status !== 'executed') {
      onStale(current)
      throw err
    }
    return current
  }
}
