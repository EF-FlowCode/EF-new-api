// eflow: 手动返还的候选项——某个用户在时间范围内的消费日志，以及运营在其中的勾选。
import { useCallback, useMemo, useRef, useState } from 'react'
import { skipToken, useQuery } from '@tanstack/react-query'
import { buildCandidateQuery, refundErrorMessage } from '../lib/refund-requests'
import {
  eligibleCandidates,
  preselectPicks,
  type RefundPicks,
} from '../lib/refund-selection'
import {
  listRefundCandidates,
  type RefundCandidate,
  type RefundCandidateQuery,
} from '../lib/refunds'
import type { RefundFeedback } from './use-refund-feedback'

// 运营工具的读取：只在点按钮时取一次，不重试、不在切回窗口时自动刷新、不留缓存，
// 断网时立刻失败而不是挂起；500 由页面自己的错误提示处理。
export const REFUND_READ_OPTIONS = {
  retry: false,
  staleTime: Infinity,
  gcTime: 0,
  refetchOnWindowFocus: false,
  refetchOnReconnect: false,
  refetchOnMount: false,
  networkMode: 'always',
  meta: { handlesServerError: true },
} as const

const FALLBACK = 'Failed to load refund candidates'
const NO_ITEMS: RefundCandidate[] = []

type CandidateRequest = { query: RefundCandidateQuery; seq: number }

export function useRefundCandidates(feedback: RefundFeedback) {
  const [request, setRequest] = useState<CandidateRequest | null>(null)
  // 运营动过勾选后的结果；null 表示还没动过，用加载时的默认勾选。
  const [edits, setEdits] = useState<RefundPicks | null>(null)
  const seq = useRef(0)

  const query = useQuery({
    queryKey: ['usage-refunds', 'candidates', request],
    queryFn: request ? () => listRefundCandidates(request.query) : skipToken,
    ...REFUND_READ_OPTIONS,
  })

  const candidates = request ? (query.data ?? null) : null
  const items = candidates?.items ?? NO_ITEMS
  const requestIDs = request?.query.request_ids
  const initialPicks = useMemo(
    () => preselectPicks(items, requestIDs ?? []),
    [items, requestIDs]
  )
  const picks = edits ?? initialPicks
  const eligible = useMemo(() => eligibleCandidates(items), [items])

  const { begin, fail, followCandidates } = feedback
  const load = useCallback(
    (input: Parameters<typeof buildCandidateQuery>[0]) => {
      begin()
      let next: RefundCandidateQuery
      try {
        next = buildCandidateQuery(input)
      } catch (err) {
        fail(err, FALLBACK)
        return
      }
      seq.current += 1
      setEdits(null)
      setRequest({ query: next, seq: seq.current })
      followCandidates()
    },
    [begin, fail, followCandidates]
  )

  // 条件一变，之前加载的候选项和勾选全部作废，必须重新加载。
  const reset = useCallback(() => {
    setRequest(null)
    setEdits(null)
  }, [])

  const updatePicks = useCallback(
    (update: (current: RefundPicks) => RefundPicks) =>
      setEdits((current) => update(current ?? initialPicks)),
    [initialPicks]
  )

  return {
    candidates,
    items,
    eligible,
    picks,
    pickedCount: Object.keys(picks).length,
    loading: query.isFetching,
    // 每次加载加一，候选项表用它重置本地分页。
    loadSeq: request?.seq ?? 0,
    errorKey:
      request && query.error ? refundErrorMessage(query.error, FALLBACK) : '',
    load,
    reset,
    updatePicks,
  }
}

export type RefundCandidatesController = ReturnType<typeof useRefundCandidates>
