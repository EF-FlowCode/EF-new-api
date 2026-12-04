// eflow: 批量返还页顶部唯一的错误提示位。每个操作开始时清空，失败时写入；
// 候选项查询的错误直接取自 useQuery，这里只记「当前该显示哪一处的错误」。
import { useCallback, useState } from 'react'
import { refundErrorMessage } from '../lib/refund-requests'

type FeedbackState = { source: 'local' | 'candidates'; message: string }

const EMPTY: FeedbackState = { source: 'local', message: '' }

export function useRefundFeedback() {
  const [state, setState] = useState<FeedbackState>(EMPTY)

  const begin = useCallback(() => setState(EMPTY), [])
  const fail = useCallback(
    (err: unknown, fallback: string) =>
      setState({
        source: 'local',
        message: refundErrorMessage(err, fallback),
      }),
    []
  )
  // 之后显示候选项查询自己的错误，直到下一个操作开始。
  const followCandidates = useCallback(
    () => setState({ source: 'candidates', message: '' }),
    []
  )

  return { ...state, begin, fail, followCandidates }
}

export type RefundFeedback = ReturnType<typeof useRefundFeedback>
