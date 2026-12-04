// eflow: 历史返还批次列表。点「返还批次」时取一次；取到了才切到列表，
// 失败则留在原来的界面并在顶部提示。
import { useCallback } from 'react'
import { useQuery } from '@tanstack/react-query'
import { listRefunds } from '../lib/refunds'
import { REFUND_READ_OPTIONS } from './use-refund-candidates'
import type { RefundFeedback } from './use-refund-feedback'

export function useRefundHistory(
  feedback: RefundFeedback,
  onLoaded: () => void
) {
  const query = useQuery({
    queryKey: ['usage-refunds', 'batches'],
    queryFn: listRefunds,
    ...REFUND_READ_OPTIONS,
    enabled: false,
  })

  const { begin, fail } = feedback
  const { refetch } = query
  const load = useCallback(async () => {
    begin()
    const result = await refetch()
    if (result.isError) fail(result.error, 'Failed to load batches')
    else if (result.isSuccess) onLoaded()
  }, [begin, fail, onLoaded, refetch])

  return { batches: query.data ?? null, loading: query.isFetching, load }
}
