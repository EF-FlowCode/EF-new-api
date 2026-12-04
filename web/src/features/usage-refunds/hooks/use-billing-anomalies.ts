// eflow: 异常计费审核的查询结果与勾选。一次查询拿回整份明细和按用户汇总，
// 在前端分页和勾选，所以不走服务端分页骨架。
import { useCallback, useMemo, useRef, useState } from 'react'
import { skipToken, useQuery } from '@tanstack/react-query'
import {
  buildAnomalyQuery,
  refundErrorMessage,
  type BillingAnomalyConditions,
} from '../lib/refund-requests'
import { toggleLogID } from '../lib/refund-selection'
import {
  isRefundableAnomaly,
  listBillingAnomalies,
  type BillingAnomalyItem,
  type BillingAnomalyQuery,
} from '../lib/refunds'
import { REFUND_READ_OPTIONS } from './use-refund-candidates'

const FALLBACK = 'Failed to load billing anomalies'
const NO_ITEMS: BillingAnomalyItem[] = []
const NO_PICKS: ReadonlySet<number> = new Set()

type AnomalyRequest = { query: BillingAnomalyQuery; seq: number }

export function useBillingAnomalies() {
  const [request, setRequest] = useState<AnomalyRequest | null>(null)
  const [picked, setPicked] = useState<ReadonlySet<number>>(NO_PICKS)
  // 条件没通过校验时的提示；此时上一次查询的错误不再显示。
  const [localError, setLocalError] = useState<string | null>(null)
  const seq = useRef(0)

  const query = useQuery({
    queryKey: ['usage-refunds', 'anomalies', request],
    queryFn: request ? () => listBillingAnomalies(request.query) : skipToken,
    ...REFUND_READ_OPTIONS,
  })

  const data = request ? (query.data ?? null) : null
  const items = data?.items ?? NO_ITEMS
  const refundable = useMemo(() => items.filter(isRefundableAnomaly), [items])

  const load = useCallback(
    (conditions: BillingAnomalyConditions, overrideUserID?: string) => {
      let next: BillingAnomalyQuery
      try {
        next = buildAnomalyQuery(conditions, overrideUserID)
      } catch (err) {
        setLocalError(refundErrorMessage(err, FALLBACK))
        return
      }
      seq.current += 1
      setLocalError(null)
      setPicked(NO_PICKS)
      setRequest({ query: next, seq: seq.current })
    },
    []
  )

  const queryError =
    request && query.error ? refundErrorMessage(query.error, FALLBACK) : ''

  return {
    data,
    items,
    refundable,
    picked,
    loading: query.isFetching,
    // 每次查询加一，明细表用它重置本地分页。
    loadSeq: request?.seq ?? 0,
    errorKey: localError ?? queryError,
    load,
    // 表单校验没过：收起上一次查询的错误，只留字段上的提示。
    dismissError: useCallback(() => setLocalError(''), []),
    togglePick: useCallback(
      (logID: number, checked: boolean) =>
        setPicked((current) => toggleLogID(current, logID, checked)),
      []
    ),
    pickAll: useCallback(
      (checked: boolean) =>
        setPicked(
          checked ? new Set(refundable.map((item) => item.log_id)) : NO_PICKS
        ),
      [refundable]
    ),
  }
}
