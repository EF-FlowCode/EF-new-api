// eflow: 批量返还条件表单的 zod schema 与默认值。校验规则直接复用 refund-requests
// 里拼请求时用的同一批函数，表单提示和真正发请求前的校验不会各说各话。
import * as z from 'zod'
import dayjs from '@/lib/dayjs'
import {
  isFilterID,
  isOutputTokenLimit,
  refundRangeTimestamps,
  type RefundRange,
} from './refund-requests'
import { BILLING_ANOMALY, parseExcludeGroups, parseRequestIDs } from './refunds'

const rangeSchema = z.object({
  start: z.date().optional(),
  end: z.date().optional(),
})

type Issues = Pick<z.RefinementCtx, 'addIssue'>

function addIssue(ctx: Issues, path: string[], err: unknown) {
  ctx.addIssue({
    code: 'custom',
    path,
    message: err instanceof Error ? err.message : String(err),
  })
}

function checkRange(ctx: Issues, range: RefundRange) {
  try {
    refundRangeTimestamps(range)
  } catch (err) {
    addIssue(ctx, ['range'], err)
  }
}

export const refundConditionsSchema = z
  .object({
    range: rangeSchema,
    filter: z.object({
      group: z.string(),
      channel: z.string(),
      username: z.string(),
      user_id: z.string(),
      model_name: z.string(),
      token_name: z.string(),
      request_id: z.string(),
      upstream_request_id: z.string(),
    }),
    lowOutput: z.boolean(),
    maxOutput: z.string(),
    excludeGroups: z.string(),
    manual: z.object({
      user_id: z.string(),
      username: z.string(),
      model_name: z.string(),
      request_ids: z.string(),
    }),
    includeGone: z.boolean(),
    reason: z.string(),
  })
  .superRefine((values, ctx) => {
    checkRange(ctx, values.range)
    for (const key of ['channel', 'user_id'] as const) {
      if (!isFilterID(values.filter[key]))
        addIssue(ctx, ['filter', key], new Error('Invalid filter ID'))
    }
    if (values.lowOutput && !isOutputTokenLimit(values.maxOutput))
      addIssue(ctx, ['maxOutput'], new Error('Invalid output token limit'))
    try {
      parseExcludeGroups(values.excludeGroups)
    } catch (err) {
      addIssue(ctx, ['excludeGroups'], err)
    }
    const userID = values.manual.user_id.trim()
    if (!userID === !values.manual.username.trim())
      addIssue(
        ctx,
        ['manual', 'user_id'],
        new Error('Enter either a user ID or a username')
      )
    else if (userID && !isFilterID(userID))
      addIssue(ctx, ['manual', 'user_id'], new Error('Invalid filter ID'))
    try {
      parseRequestIDs(values.manual.request_ids)
    } catch (err) {
      addIssue(ctx, ['manual', 'request_ids'], err)
    }
  })

export type RefundConditions = z.infer<typeof refundConditionsSchema>

// 同一份表单按模式只校验用得到的字段：另一种模式没填的字段不该拦住当前操作。
export const FILTER_PREVIEW_FIELDS = [
  'range',
  'filter.channel',
  'filter.user_id',
  'maxOutput',
  'excludeGroups',
] as const
export const CANDIDATE_QUERY_FIELDS = [
  'range',
  'manual.user_id',
  'manual.request_ids',
] as const

// 默认查今天。去掉毫秒，时间戳才是整秒。
export function defaultRefundRange(now: Date = new Date()): RefundRange {
  return {
    start: dayjs(now).startOf('day').toDate(),
    end: dayjs(now).endOf('day').millisecond(0).toDate(),
  }
}

export function defaultRefundConditions(
  excludeGroups: string,
  now: Date = new Date()
): RefundConditions {
  return {
    range: defaultRefundRange(now),
    filter: {
      group: '',
      channel: '',
      username: '',
      user_id: '',
      model_name: '',
      token_name: '',
      request_id: '',
      upstream_request_id: '',
    },
    lowOutput: true,
    maxOutput: '1',
    excludeGroups,
    manual: { user_id: '', username: '', model_name: '', request_ids: '' },
    includeGone: false,
    reason: '',
  }
}

export const billingAnomalyConditionsSchema = z
  .object({
    range: rangeSchema,
    anomaly: z.string(),
    user_id: z.string(),
    channel: z.string(),
    model_name: z.string(),
  })
  .superRefine((values, ctx) => {
    checkRange(ctx, values.range)
    for (const key of ['user_id', 'channel'] as const) {
      if (!isFilterID(values[key].trim()))
        addIssue(ctx, [key], new Error('Invalid filter ID'))
    }
  })

export type BillingAnomalyFormValues = z.infer<
  typeof billingAnomalyConditionsSchema
>

export function defaultBillingAnomalyConditions(
  now: Date = new Date()
): BillingAnomalyFormValues {
  return {
    range: defaultRefundRange(now),
    anomaly: String(BILLING_ANOMALY.inputEstimated),
    user_id: '',
    channel: '',
    model_name: '',
  }
}
