import { useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { useSearch, useNavigate } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { getRequestErrorMessage } from '@/lib/api'
import {
  ServerDataTable,
  getSingleFilter,
  useServerTable,
} from '@/components/data-table'
import { fetchSubjects, unblockRiskSubject } from '../../api'
import type { RiskSubject } from '../../types'
import { SubjectUnblockDialog } from './subject-unblock-dialog'
import { useSubjectsColumns } from './subjects-columns'

// eflow: 宽松读取 search，兼容 /risk-center 与 /admin/security/distribution。

type SubjectsTableProps = {
  /** 所在视图不可见时不请求 */
  enabled?: boolean
  /** 解封成功后调用：概览里的封禁主体数会跟着变 */
  onChanged?: () => void
}

/** 分发检测 · 主体列表。URL 参数前缀 subjects（subjectsPage / subjectsScope …） */
export function SubjectsTable({
  enabled = true,
  onChanged,
}: SubjectsTableProps) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  // 弹窗关闭后仍保留对象，关闭动画期间确认框内容不会闪空
  const [unblockTarget, setUnblockTarget] = useState<RiskSubject | null>(null)
  const [unblockDialogOpen, setUnblockDialogOpen] = useState(false)
  const [unblockingId, setUnblockingId] = useState<number | null>(null)

  const columns = useSubjectsColumns({
    unblockingId,
    onUnblock: (subject) => {
      setUnblockTarget(subject)
      setUnblockDialogOpen(true)
    },
  })

  const controller = useServerTable<RiskSubject>({
    queryKey: ['risk-center', 'subjects'],
    queryFn: (params, signal) =>
      fetchSubjects(
        {
          page: params.page,
          pageSize: params.pageSize,
          scope: getSingleFilter(params, 'scope'),
          status: getSingleFilter(params, 'status'),
          keyword: params.keyword,
        },
        signal
      ),
    columns,
    search: useSearch({ strict: false }),
    navigate: useNavigate() as never,
    paramPrefix: 'subjects',
    defaultPageSize: 10,
    searchKey: 'keyword',
    filters: [
      {
        columnId: 'scope',
        title: t('Scope'),
        options: [
          { value: 'token', label: t('API key') },
          { value: 'user', label: t('User') },
        ],
      },
      {
        columnId: 'status',
        title: t('Status'),
        options: [
          { value: 'normal', label: t('Normal') },
          { value: 'observe', label: t('Observing') },
          { value: 'blocked', label: t('Blocked') },
        ],
      },
    ],
    getRowId: (subject) => String(subject.id),
    errorMessage: t('Failed to load subjects'),
    enabled,
  })

  const handleUnblock = async (subject: RiskSubject) => {
    if (!subject.group) return
    setUnblockingId(subject.id)
    try {
      await unblockRiskSubject(
        subject.subject_type,
        subject.subject_id,
        subject.group
      )
      toast.success(t('Subject unblocked'))
      setUnblockDialogOpen(false)
      // 解封会记一条风控事件，事件列表下次打开时要重取
      void queryClient.invalidateQueries({
        queryKey: ['risk-center', 'distribution-incidents'],
      })
      onChanged?.()
      await controller.refresh()
    } catch (error) {
      // 失败时保留确认框，可以直接重试
      toast.error(getRequestErrorMessage(error, t('Failed to unblock subject')))
    } finally {
      setUnblockingId(null)
    }
  }

  return (
    <>
      <ServerDataTable
        controller={controller}
        searchPlaceholder={t('Keyword')}
        emptyTitle={t('No subjects')}
        pagination='inline'
      />
      <SubjectUnblockDialog
        open={unblockDialogOpen}
        subject={unblockTarget}
        isLoading={unblockingId !== null}
        onConfirm={(subject) => void handleUnblock(subject)}
        onCancel={() => setUnblockDialogOpen(false)}
      />
    </>
  )
}
