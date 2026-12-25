import { useState } from 'react'
import { Link, useSearch, useNavigate } from '@tanstack/react-router'
import { ReceiptText } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { useSystemConfigStore } from '@/stores/system-config-store'
import { getRequestErrorMessage } from '@/lib/api'
import { useAdminView, useStaffView } from '@/hooks/use-admin-view'
import { Button } from '@/components/ui/button'
import {
  ListEmpty,
  ServerDataTable,
  getSingleFilter,
  useServerTable,
} from '@/components/data-table'
import { adminCompleteTopup, fetchTopups } from '../api'
import { TOPUP_STATUS_VALUES, getTopupStatusBadge } from '../constants'
import { toTradeNoKeyword } from '../lib'
import type { TopupRecord, TopupStatus } from '../types'
import { TopupCompleteDialog } from './topup-complete-dialog'
import { useTopupHistoryColumns } from './topup-history-columns'
import { TopupUserFilter } from './topup-user-filter'

// eflow: 宽松读取 search，兼容 /topup-history 与 /admin/finance/orders。

export function TopupHistoryTable() {
  const { t } = useTranslation()
  // 货币设置变化时重新渲染额度
  useSystemConfigStore((state) => state.config.currency)
  // 管理端：客服 (role>=5) 也能看全部用户的充值记录，但只读；补单只有管理员能做
  const staff = useStaffView()
  const canCompleteTopup = useAdminView()
  const search = useSearch({ strict: false })
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  const navigate = useNavigate() as unknown as (opts: any) => void
  const [pendingOrder, setPendingOrder] = useState<TopupRecord | null>(null)
  const [completingTradeNo, setCompletingTradeNo] = useState<string | null>(
    null
  )

  const columns = useTopupHistoryColumns({
    showUser: staff,
    canComplete: canCompleteTopup,
    completingTradeNo,
    onComplete: setPendingOrder,
    onUser: (userId) => {
      void navigate({
        search: (previous: Record<string, unknown>) => ({
          ...previous,
          page: undefined,
          filter: undefined,
          userId,
        }),
      })
    },
  })

  const controller = useServerTable<TopupRecord>({
    queryKey: ['topup-history', staff],
    queryFn: (params, signal) =>
      fetchTopups(
        {
          page: params.page,
          pageSize: params.pageSize,
          keyword: toTradeNoKeyword(params.keyword),
          userId: staff
            ? (params.extra.userId as number | undefined)
            : undefined,
          status: getSingleFilter(params, 'status') as TopupStatus | undefined,
          startTime: params.startTime,
          endTime: params.endTime,
          admin: staff,
        },
        signal
      ),
    columns,
    search,
    navigate,
    defaultPageSize: 20,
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
    extraKeys: staff ? ['userId'] : undefined,
    dateRange: true,
    getRowId: (record) => String(record.id),
    columnVisibilityKey: staff ? 'admin-topup-history' : 'topup-history',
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
      setPendingOrder(null)
    }
  }

  const filtered =
    controller.params.keyword !== '' ||
    Object.keys(controller.params.filters).length > 0 ||
    controller.hasAdditionalFilters
  // 请求途中 total 是上一组条件的占位数据，只在请求结束后更新判断，
  // 否则清空搜索词时会把工具栏换掉、输入框丢焦点
  const [neverToppedUp, setNeverToppedUp] = useState(false)
  const settled = controller.isFetching
    ? neverToppedUp
    : !filtered && !controller.isError && controller.total === 0
  if (settled !== neverToppedUp) setNeverToppedUp(settled)

  if (!staff && !filtered && settled) {
    return (
      <div className='rounded-lg border'>
        <ListEmpty
          icon={<ReceiptText className='size-6' />}
          title={t('No topup records')}
          description={t('Orders appear here after you top up.')}
        >
          <Button size='sm' asChild>
            <Link to='/wallet'>{t('Recharge')}</Link>
          </Button>
        </ListEmpty>
      </div>
    )
  }

  const hasPending = controller.items.some((item) => item.status === 'pending')

  return (
    <>
      {!staff && hasPending && (
        <p className='bg-muted/40 text-muted-foreground mb-3 rounded-lg border px-4 py-2.5 text-sm'>
          {t(
            'Orders awaiting payment are unpaid or still being confirmed. Quota is added once the payment is confirmed.'
          )}{' '}
          {t('Paid but not credited?')}{' '}
          <Link
            to='/tickets'
            className='text-primary underline underline-offset-4'
          >
            {t('Submit a ticket')}
          </Link>
        </p>
      )}
      <ServerDataTable
        controller={controller}
        searchPlaceholder={t('Search trade number')}
        toolbarFilters={
          staff ? (
            <TopupUserFilter
              value={controller.extra.userId as number | undefined}
              onChange={(userId) => controller.setExtra({ userId })}
            />
          ) : undefined
        }
        showRefresh
        emptyTitle={filtered ? t('No matching results') : t('No topup records')}
        emptyDescription={
          filtered ? t('Try a different keyword or filter.') : undefined
        }
      />
      <TopupCompleteDialog
        order={pendingOrder}
        isLoading={completingTradeNo !== null}
        onConfirm={(tradeNo) => void handleComplete(tradeNo)}
        onCancel={() => setPendingOrder(null)}
      />
    </>
  )
}
