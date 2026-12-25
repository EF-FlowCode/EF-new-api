import { useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { useSearch, useNavigate } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { getRequestErrorMessage } from '@/lib/api'
import { ServerDataTable, useServerTable } from '@/components/data-table'
import {
  fetchEnforcementCounters,
  resetEnforcementCounter,
  unbanEnforcementUser,
} from '../../api'
import type { EnforcementCounter } from '../../types'
import {
  EnforcementActionDialog,
  type EnforcementActionTarget,
} from './enforcement-action-dialog'
import { useEnforcementCountersColumns } from './enforcement-counters-columns'

// eflow: 宽松读取 search，兼容 /risk-center 与 /admin/security/enforcement。

type EnforcementCountersTableProps = {
  /** 所在视图不可见时不请求 */
  enabled?: boolean
}

/** 执行 · 用户命中计数。URL 参数前缀 enforcementCounters */
export function EnforcementCountersTable({
  enabled = true,
}: EnforcementCountersTableProps) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  // 弹窗关闭后仍保留对象，关闭动画期间确认框内容不会闪空
  const [actionTarget, setActionTarget] =
    useState<EnforcementActionTarget | null>(null)
  const [actionDialogOpen, setActionDialogOpen] = useState(false)
  const [busyId, setBusyId] = useState<number | null>(null)

  const columns = useEnforcementCountersColumns({
    busyId,
    onAction: (action, counter) => {
      setActionTarget({ action, counter })
      setActionDialogOpen(true)
    },
  })

  const controller = useServerTable<EnforcementCounter>({
    queryKey: ['risk-center', 'enforcement-counters'],
    queryFn: (params, signal) =>
      fetchEnforcementCounters(
        { page: params.page, pageSize: params.pageSize },
        signal
      ),
    columns,
    search: useSearch({ strict: false }),
    navigate: useNavigate() as never,
    paramPrefix: 'enforcementCounters',
    defaultPageSize: 10,
    getRowId: (counter) => String(counter.id),
    errorMessage: t('Failed to load counters'),
    enabled,
  })

  const handleAction = async ({ action, counter }: EnforcementActionTarget) => {
    const isUnban = action === 'unban'
    setBusyId(counter.id)
    try {
      if (isUnban) {
        await unbanEnforcementUser(counter.id)
      } else {
        await resetEnforcementCounter(counter.id)
      }
      toast.success(isUnban ? t('User unbanned') : t('Counter reset'))
      setActionDialogOpen(false)
      // 两种操作都会记一条执行事件，事件列表下次打开时要重取
      void queryClient.invalidateQueries({
        queryKey: ['risk-center', 'enforcement-incidents'],
      })
      await controller.refresh()
    } catch (error) {
      // 失败时保留确认框，可以直接重试
      toast.error(
        getRequestErrorMessage(
          error,
          isUnban ? t('Failed to unban user') : t('Failed to reset counter')
        )
      )
    } finally {
      setBusyId(null)
    }
  }

  return (
    <>
      <ServerDataTable
        controller={controller}
        emptyTitle={t('No counters')}
        showRefresh
        pagination='inline'
      />
      <EnforcementActionDialog
        open={actionDialogOpen}
        target={actionTarget}
        isLoading={busyId !== null}
        onConfirm={(target) => void handleAction(target)}
        onCancel={() => setActionDialogOpen(false)}
      />
    </>
  )
}
