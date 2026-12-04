// eflow: 返还批次的明细表——可返还 / 已跳过 / 全部三档筛选，本地分页，纯展示。
import { useMemo } from 'react'
import type { ColumnDef } from '@tanstack/react-table'
import { useTranslation } from 'react-i18next'
import { formatLogQuota, formatTimestampToDate } from '@/lib/format'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { refundStatusLabel } from '../lib/refund-labels'
import { filterRefundItems } from '../lib/refund-selection'
import type { RefundItem, RefundView } from '../lib/refunds'
import { LocalDataTable } from './local-data-table'

type PreviewItemsTableProps = {
  view: RefundView
  itemFilter: string
  onItemFilterChange: (itemFilter: string) => void
  // 换批次或重新展示时变化，用来把分页重置回第一页。
  resetKey: number
}

export function PreviewItemsTable({
  view,
  itemFilter,
  onItemFilterChange,
  resetKey,
}: PreviewItemsTableProps) {
  const { t } = useTranslation()
  const executed = view.status === 'executed'
  const eligibleLabel = executed ? 'Balance returned' : 'Eligible'
  const visibleItems = useMemo(
    () => filterRefundItems(view.items, itemFilter),
    [itemFilter, view.items]
  )

  const columns = useMemo<ColumnDef<RefundItem>[]>(
    () => [
      {
        id: 'log_id',
        header: () => t('Log ID'),
        meta: { className: 'w-24 tabular-nums' },
        cell: ({ row }) => row.original.log_id || '-',
      },
      {
        id: 'created_at',
        header: () => t('Time'),
        meta: { className: 'w-40 tabular-nums' },
        cell: ({ row }) => formatTimestampToDate(row.original.created_at),
      },
      {
        id: 'user',
        header: () => t('User'),
        meta: { className: 'w-40 break-all whitespace-normal' },
        cell: ({ row }) =>
          row.original.user_id ? (
            <>
              {row.original.username}{' '}
              <span className='text-muted-foreground'>
                #{row.original.user_id}
              </span>
            </>
          ) : (
            '-'
          ),
      },
      {
        id: 'model_name',
        header: () => t('Model'),
        meta: { className: 'w-44 break-all whitespace-normal' },
        cell: ({ row }) => row.original.model_name || '-',
      },
      {
        id: 'request_id',
        header: () => t('Request ID'),
        meta: { className: 'break-all whitespace-normal' },
        // 等宽小字只用在单元格内容上，表头保持和其它列一致。
        cell: ({ row }) => (
          <span className='font-mono text-xs'>
            {row.original.request_id || '-'}
          </span>
        ),
      },
      {
        id: 'quota',
        header: () => t('Amount'),
        meta: { className: 'w-32 text-end tabular-nums' },
        cell: ({ row }) => {
          const item = row.original
          return (
            <>
              {formatLogQuota(item.quota)}
              {!!item.original_quota && item.original_quota !== item.quota && (
                <div className='text-muted-foreground text-xs'>
                  {t('Original charge')}: {formatLogQuota(item.original_quota)}
                </div>
              )}
            </>
          )
        },
      },
      {
        id: 'status',
        header: () => t('Status'),
        meta: { className: 'w-40 break-words whitespace-normal' },
        cell: ({ row }) => {
          const item = row.original
          return (
            <>
              <span>
                {item.status === 'eligible'
                  ? t(eligibleLabel)
                  : t('Skipped: {{reason}}', {
                      reason: t(refundStatusLabel(item.status)),
                    })}
              </span>
              {item.refund_batch_id && (
                <div className='text-muted-foreground mt-1 text-xs break-all'>
                  {t('Refund batch')}: {item.refund_batch_id}
                </div>
              )}
            </>
          )
        },
      },
    ],
    [eligibleLabel, t]
  )

  return (
    <>
      <Tabs value={itemFilter} onValueChange={onItemFilterChange}>
        <TabsList className='flex h-auto flex-wrap'>
          <TabsTrigger value='eligible'>
            {t(eligibleLabel)} ({view.count})
          </TabsTrigger>
          <TabsTrigger value='skipped'>
            {t('Skipped')} ({view.items.length - view.count})
          </TabsTrigger>
          <TabsTrigger value='all'>
            {t('All')} ({view.items.length})
          </TabsTrigger>
        </TabsList>
      </Tabs>
      <LocalDataTable
        key={`${resetKey}-${itemFilter}`}
        data={visibleItems}
        columns={columns}
        getRowId={(item, index) => `${item.log_id}-${index}`}
        pageSize={50}
        emptyTitle={t('No records found')}
        className='max-h-[32rem] rounded-md border'
        tableClassName='min-w-[56rem]'
        headerClassName='bg-background sticky top-0'
      />
    </>
  )
}
