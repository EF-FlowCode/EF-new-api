import { type ColumnDef } from '@tanstack/react-table'
import { Coins } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { formatTimestampToDate } from '@/lib/format'
import { cn } from '@/lib/utils'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { getPaymentMethodLabel, getTopupStatusBadge } from '../constants'
import type { TopupRecord } from '../types'

type TopupHistoryColumnsOptions = {
  /** 管理视角（管理员 / 客服看全部用户订单）才显示「用户」列 */
  showUser: boolean
  /** 只有管理员能补单；客服只读，不显示操作列 */
  canComplete: boolean
  /** 正在补单的订单号，对应按钮禁用 */
  completingTradeNo: string | null
  onComplete: (record: TopupRecord) => void
}

export function useTopupHistoryColumns(
  options: TopupHistoryColumnsOptions
): ColumnDef<TopupRecord>[] {
  const { showUser, canComplete, completingTradeNo, onComplete } = options
  const { t } = useTranslation()

  const userColumn: ColumnDef<TopupRecord> = {
    id: 'username',
    accessorFn: (record) => record.username || record.user_id,
    header: t('User'),
    meta: { label: t('User'), className: 'w-28' },
    cell: ({ row }) => {
      const { username, user_id: userId } = row.original
      return (
        <span className='font-mono text-xs'>
          {username || (userId ? `#${userId}` : '—')}
        </span>
      )
    },
  }

  const actionsColumn: ColumnDef<TopupRecord> = {
    id: 'actions',
    header: t('Actions'),
    meta: { label: t('Actions'), className: 'w-24' },
    cell: ({ row }) => {
      const record = row.original
      if (record.status !== 'pending') return null
      return (
        <Button
          size='sm'
          variant='outline'
          disabled={completingTradeNo === record.trade_no}
          onClick={() => onComplete(record)}
        >
          {t('Complete')}
        </Button>
      )
    },
    enableHiding: false,
  }

  return [
    {
      accessorKey: 'trade_no',
      header: t('Trade no.'),
      meta: { label: t('Trade no.'), mobileTitle: true },
      cell: ({ row }) => (
        <span className='font-mono text-xs break-all'>
          {row.original.trade_no}
        </span>
      ),
      enableHiding: false,
    },
    ...(showUser ? [userColumn] : []),
    {
      accessorKey: 'payment_method',
      header: t('Payment'),
      meta: { label: t('Payment'), className: 'w-32' },
      cell: ({ row }) => getPaymentMethodLabel(row.original.payment_method),
    },
    {
      accessorKey: 'amount',
      header: t('Quota'),
      meta: { label: t('Quota'), className: 'w-32' },
      cell: ({ row }) => (
        <span className='inline-flex items-center gap-1'>
          <Coins className='text-muted-foreground/70 h-3.5 w-3.5' />
          <span className='font-mono'>{row.original.amount}</span>
        </span>
      ),
    },
    {
      accessorKey: 'money',
      header: t('Amount'),
      meta: { label: t('Amount'), className: 'w-28' },
      cell: ({ row }) => (
        <span className='text-rose-600 dark:text-rose-400'>
          ¥{(row.original.money ?? 0).toFixed(2)}
        </span>
      ),
    },
    {
      accessorKey: 'status',
      header: t('Status'),
      meta: { label: t('Status'), className: 'w-28', mobileBadge: true },
      cell: ({ row }) => {
        const badge = getTopupStatusBadge(row.original.status)
        return (
          <Badge
            variant='outline'
            className={cn('font-normal', badge.className)}
          >
            {t(badge.label)}
          </Badge>
        )
      },
    },
    ...(canComplete ? [actionsColumn] : []),
    {
      accessorKey: 'create_time',
      header: t('Created'),
      meta: { label: t('Created'), className: 'w-44' },
      cell: ({ row }) => (
        <span className='text-muted-foreground text-xs'>
          {formatTimestampToDate(row.original.create_time)}
        </span>
      ),
    },
  ]
}
