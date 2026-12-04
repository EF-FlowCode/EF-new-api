import { useState } from 'react'
import { getRouteApi } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { getRequestErrorMessage } from '@/lib/api'
import { useIsAdmin, useIsStaff } from '@/hooks/use-admin'
import {
  ServerDataTable,
  getSingleFilter,
  useServerTable,
} from '@/components/data-table'
import { adminCompleteTopup, fetchTopups } from '../api'
import { TOPUP_STATUS_VALUES, getTopupStatusBadge } from '../constants'
import type { TopupRecord, TopupStatus } from '../types'
import { TopupCompleteDialog } from './topup-complete-dialog'
import { useTopupHistoryColumns } from './topup-history-columns'

const route = getRouteApi('/_authenticated/topup-history/')

export function TopupHistoryTable() {
  const { t } = useTranslation()
  // 客服 (role>=5) 也走「管理视角」拉全部用户的充值记录，但只读；补单只有管理员能做
  const staff = useIsStaff()
  const canCompleteTopup = useIsAdmin()
  const [pendingTradeNo, setPendingTradeNo] = useState<string | null>(null)
  const [completingTradeNo, setCompletingTradeNo] = useState<string | null>(
    null
  )

  const columns = useTopupHistoryColumns({
    showUser: staff,
    canComplete: canCompleteTopup,
    completingTradeNo,
    onComplete: (record) => setPendingTradeNo(record.trade_no),
  })

  const controller = useServerTable<TopupRecord>({
    queryKey: ['topup-history', staff],
    queryFn: (params, signal) =>
      fetchTopups(
        {
          page: params.page,
          pageSize: params.pageSize,
          keyword: params.keyword || undefined,
          status: getSingleFilter(params, 'status') as TopupStatus | undefined,
          startTime: params.startTime,
          endTime: params.endTime,
          admin: staff,
        },
        signal
      ),
    columns,
    search: route.useSearch(),
    navigate: route.useNavigate(),
    defaultPageSize: 10,
    searchKey: 'filter',
    filters: [
      {
        columnId: 'status',
        title: t('Status'),
        options: TOPUP_STATUS_VALUES.map((status) => ({
          value: status,
          label: t(getTopupStatusBadge(status).label),
        })),
      },
    ],
    dateRange: true,
    getRowId: (record) => String(record.id),
    errorMessage: t('Failed to load topup history'),
  })

  const handleComplete = async (tradeNo: string) => {
    setCompletingTradeNo(tradeNo)
    try {
      await adminCompleteTopup(tradeNo)
      toast.success(t('Order completed'))
      await controller.refresh()
    } catch (error) {
      toast.error(getRequestErrorMessage(error, t('Failed to complete order')))
    } finally {
      setCompletingTradeNo(null)
      setPendingTradeNo(null)
    }
  }

  return (
    <>
      <ServerDataTable
        controller={controller}
        searchPlaceholder={t('Search trade number')}
        emptyTitle={t('No topup records')}
      />
      <TopupCompleteDialog
        tradeNo={pendingTradeNo}
        isLoading={completingTradeNo !== null}
        onConfirm={(tradeNo) => void handleComplete(tradeNo)}
        onCancel={() => setPendingTradeNo(null)}
      />
    </>
  )
}
