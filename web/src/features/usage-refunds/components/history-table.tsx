// eflow: 历史返还批次表——纯展示，点创建时间打开对应批次。
import { useMemo } from 'react'
import type { ColumnDef } from '@tanstack/react-table'
import { useTranslation } from 'react-i18next'
import { formatLogQuota, formatTimestampToDate } from '@/lib/format'
import { Button } from '@/components/ui/button'
import type { RefundBatch } from '../lib/refunds'
import { LocalDataTable } from './local-data-table'

type HistoryTableProps = {
  batches: RefundBatch[]
  busy: boolean
  onOpen: (id: string) => void
}

export function HistoryTable({ batches, busy, onOpen }: HistoryTableProps) {
  const { t } = useTranslation()

  const columns = useMemo<ColumnDef<RefundBatch>[]>(
    () => [
      {
        id: 'created_at',
        header: () => t('Created at'),
        cell: ({ row }) => (
          <Button
            variant='link'
            disabled={busy}
            onClick={() => onOpen(row.original.id)}
          >
            {formatTimestampToDate(row.original.created_at)}
          </Button>
        ),
      },
      {
        id: 'reason',
        header: () => t('Refund reason'),
        meta: { className: 'max-w-64 break-words whitespace-normal' },
        cell: ({ row }) => row.original.reason,
      },
      {
        id: 'quota',
        header: () => t('Amount'),
        cell: ({ row }) => formatLogQuota(row.original.quota),
      },
      {
        id: 'status',
        header: () => t('Status'),
        cell: ({ row }) =>
          t(
            row.original.status === 'executed' ? 'Balance returned' : 'Preview'
          ),
      },
    ],
    [busy, onOpen, t]
  )

  return (
    <LocalDataTable
      data={batches}
      columns={columns}
      getRowId={(batch) => batch.id}
      emptyTitle={t('No records found')}
      className='max-h-[32rem]'
    />
  )
}
