import { type ColumnDef } from '@tanstack/react-table'
import { useTranslation } from 'react-i18next'
import { formatTimestampToDate } from '@/lib/format'
import { cn } from '@/lib/utils'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { CopyButton } from '@/components/copy-button'
import { getPaymentMethodLabel, getTopupStatusBadge } from '../constants'
import { formatPaymentAmount, formatTopupQuota } from '../lib'
import type { TopupRecord } from '../types'

type TopupHistoryColumnsOptions = {
  /** 管理视角（管理员 / 客服看全部用户订单）才显示「用户」列 */
  showUser: boolean
  onUser: (id: number) => void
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
    meta: { label: t('User'), className: 'w-[10%] text-center' },
    cell: ({ row }) => {
      const { username, user_id: userId } = row.original
      if (!userId) return username || '—'
      return (
        <Button
          size='sm'
          variant='ghost'
          className='text-primary -ms-2 max-w-full px-2 tabular-nums hover:underline sm:ms-0 md:max-w-40'
          title={t('Filter by user ID')}
          aria-label={t('Filter by user ID') + ' #' + userId}
          onClick={() => options.onUser(userId)}
        >
          {username && <span className='truncate'>{username}</span>}#{userId}
        </Button>
      )
    },
  }

  const actionsColumn: ColumnDef<TopupRecord> = {
    id: 'actions',
    header: t('Actions'),
    meta: {
      label: t('Actions'),
      className: 'w-[8%] text-center',
    },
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
      meta: {
        label: t('Trade no.'),
        mobileTitle: true,
        className: 'w-[24%] text-center',
      },
      cell: ({ row }) => (
        <CopyButton
          value={row.original.trade_no}
          size='sm'
          tooltip={t('Copy trade number')}
          aria-label={t('Copy trade number') + ' ' + row.original.trade_no}
          className='-ms-2 h-auto min-h-8 max-w-full flex-row-reverse px-2 text-start font-mono text-xs font-normal whitespace-normal sm:ms-0 sm:text-center'
          iconClassName='size-3.5 text-muted-foreground'
        >
          {/* 列多时表格会把可折行的列压到最窄，桌面端给一个下限 */}
          <span className='min-w-0 break-all md:min-w-40'>
            {row.original.trade_no}
          </span>
        </CopyButton>
      ),
      enableHiding: false,
    },
    ...(showUser ? [userColumn] : []),
    {
      accessorKey: 'payment_method',
      header: t('Payment'),
      meta: {
        label: t('Payment'),
        className: 'w-[12%] text-center text-muted-foreground',
      },
      cell: ({ row }) => getPaymentMethodLabel(row.original.payment_method, t),
    },
    {
      accessorKey: 'money',
      header: t('Payment amount'),
      meta: {
        label: t('Payment amount'),
        className: 'w-[10%] text-center tabular-nums',
      },
      cell: ({ row }) => (
        <span className='font-semibold'>
          {formatPaymentAmount(row.original.money)}
        </span>
      ),
    },
    {
      accessorKey: 'amount',
      header: t('Top-up quota'),
      meta: {
        label: t('Top-up quota'),
        className: 'w-[10%] text-center tabular-nums',
      },
      cell: ({ row }) => formatTopupQuota(row.original),
    },
    {
      accessorKey: 'status',
      header: t('Status'),
      meta: {
        label: t('Status'),
        className: 'w-[10%] text-center',
        mobileBadge: true,
      },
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
    {
      accessorKey: 'create_time',
      header: t('Created'),
      meta: {
        label: t('Created'),
        className: 'w-[18%] text-center whitespace-normal tabular-nums',
      },
      cell: ({ row }) => (
        <span className='text-muted-foreground inline-block text-xs md:min-w-20'>
          {formatTimestampToDate(row.original.create_time)}
        </span>
      ),
    },
    ...(canComplete ? [actionsColumn] : []),
  ]
}
