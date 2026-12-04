// eflow: 当前返还批次——预览、执行、刷新/打开已有批次，以及结果区的展示状态。
import { useCallback, useReducer } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import {
  buildPreviewSelection,
  executeRefundWithRecovery,
  type RefundPreviewInput,
} from '../lib/refund-requests'
import {
  initialRefundScreen,
  refundScreenReducer,
} from '../lib/refund-selection'
import {
  executeRefund,
  getRefund,
  previewRefund,
  REFUND_EXCLUDE_GROUPS_KEY,
  type RefundView,
} from '../lib/refunds'
import type { RefundFeedback } from './use-refund-feedback'

// 断网时立刻失败，不让一次「执行返还」挂起到网络恢复后再悄悄发出。
const MUTATION_OPTIONS = { retry: false, networkMode: 'always' } as const

export function useRefundPreview(feedback: RefundFeedback) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [screen, dispatch] = useReducer(
    refundScreenReducer,
    initialRefundScreen
  )
  const { begin, fail } = feedback

  const showView = useCallback(
    (view: RefundView) => dispatch({ type: 'show-view', view }),
    []
  )

  const previewMutation = useMutation({
    ...MUTATION_OPTIONS,
    mutationFn: async (input: RefundPreviewInput) => {
      const { selection, rememberExcludeGroups } = buildPreviewSelection(input)
      if (rememberExcludeGroups !== undefined)
        localStorage.setItem(REFUND_EXCLUDE_GROUPS_KEY, rememberExcludeGroups)
      return previewRefund(selection)
    },
    onMutate: begin,
    onSuccess: showView,
    onError: (err) =>
      fail(err, 'Refund preview failed; no balance was changed'),
  })

  const executeMutation = useMutation({
    ...MUTATION_OPTIONS,
    mutationFn: (view: RefundView) =>
      executeRefundWithRecovery(
        view,
        { execute: executeRefund, get: getRefund },
        showView
      ),
    onMutate: begin,
    onSuccess: async (view) => {
      showView(view)
      toast.success(t('Balance returned'))
      await Promise.all(
        ['logs', 'account-summary', 'personal-refunds'].map((key) =>
          queryClient.invalidateQueries({ queryKey: [key] })
        )
      )
    },
    onError: (err) =>
      fail(err, 'refund operation failed; query the batch before retrying'),
  })

  // 刷新当前批次、从历史列表打开某个批次。
  const openMutation = useMutation({
    ...MUTATION_OPTIONS,
    mutationFn: (id: string) => getRefund(id),
    onMutate: begin,
    onSuccess: showView,
    onError: (err) => fail(err, 'Failed to load batch'),
  })

  const { mutate: runExecute } = executeMutation
  const execute = useCallback(() => {
    // 没有勾选「已确认」就不发执行请求，按钮的禁用只是界面上的第二道。
    if (!screen.view || !screen.confirmed) {
      begin()
      return
    }
    runExecute(screen.view)
  }, [begin, runExecute, screen.confirmed, screen.view])

  return {
    ...screen,
    busy:
      previewMutation.isPending ||
      executeMutation.isPending ||
      openMutation.isPending,
    preview: previewMutation.mutate,
    execute,
    open: openMutation.mutate,
    showHistory: () => dispatch({ type: 'show-history' }),
    back: () => dispatch({ type: 'back' }),
    setItemFilter: (itemFilter: string) =>
      dispatch({ type: 'set-item-filter', itemFilter }),
    setConfirmed: (confirmed: boolean) =>
      dispatch({ type: 'set-confirmed', confirmed }),
  }
}

export type RefundPreviewController = ReturnType<typeof useRefundPreview>
