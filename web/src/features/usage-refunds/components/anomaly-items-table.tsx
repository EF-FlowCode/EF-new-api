// eflow: 异常计费明细表——本地分页，可返还的记录可勾选。列定义保持稳定，
// 勾选状态经 context 传给单元格，避免每次勾选都重新挂载整列。
import { createContext, useContext, useMemo } from 'react'
import type { ColumnDef } from '@tanstack/react-table'
import { useTranslation } from 'react-i18next'
import { formatLogQuota, formatTimestampToDate } from '@/lib/format'
import { Badge } from '@/components/ui/badge'
import { Checkbox } from '@/components/ui/checkbox'
import { anomalyLabels } from '../lib/refund-labels'
import {
  BILLING_ANOMALY,
  isRefundableAnomaly,
  type BillingAnomalyItem,
} from '../lib/refunds'
import { LocalDataTable } from './local-data-table'

type PickState = {
  picked: ReadonlySet<number>
  refundableCount: number
  onToggle: (logID: number, checked: boolean) => void
  onToggleAll: (checked: boolean) => void
}

type AnomalyItemsTableProps = PickState & {
  items: BillingAnomalyItem[]
  loading: boolean
}

const PickContext = createContext<PickState>({
  picked: new Set(),
  refundableCount: 0,
  onToggle: () => {},
  onToggleAll: () => {},
})

function SelectAllHeader() {
  const { t } = useTranslation()
  const { picked, refundableCount, onToggleAll } = useContext(PickContext)
  return (
    <Checkbox
      aria-label={t('Select all')}
      checked={refundableCount > 0 && picked.size === refundableCount}
      disabled={!refundableCount}
      onCheckedChange={(value) => onToggleAll(value === true)}
    />
  )
}

function SelectCell({ item }: { item: BillingAnomalyItem }) {
  const { picked, onToggle } = useContext(PickContext)
  return (
    <Checkbox
      aria-label={String(item.log_id)}
      checked={picked.has(item.log_id)}
      disabled={!isRefundableAnomaly(item)}
      onCheckedChange={(value) => onToggle(item.log_id, value === true)}
    />
  )
}

function AnomalyCell({ item }: { item: BillingAnomalyItem }) {
  const { t } = useTranslation()
  if (!item.anomaly) return <Badge variant='outline'>{t('Unflagged')}</Badge>
  return (
    <Badge
      variant={
        item.anomaly === BILLING_ANOMALY.inputEstimated
          ? 'destructive'
          : 'secondary'
      }
    >
      {t(anomalyLabels[item.anomaly] ?? String(item.anomaly))}
    </Badge>
  )
}

function StatusCell({ item }: { item: BillingAnomalyItem }) {
  const { t } = useTranslation()
  return (
    <>
      {item.anomaly === BILLING_ANOMALY.noUpstreamUsage
        ? t('Audit only')
        : item.status === 'eligible'
          ? t('Eligible')
          : t(
              item.status === 'already_refunded'
                ? 'Already refunded'
                : 'Not refundable'
            )}
      {item.refund_batch_id && (
        <div className='text-muted-foreground mt-1 text-xs break-all'>
          {t('Refund batch')}: {item.refund_batch_id}
          {item.refunded_quota
            ? ` · ${formatLogQuota(item.refunded_quota)}`
            : ''}
        </div>
      )}
    </>
  )
}

export function AnomalyItemsTable({
  items,
  loading,
  picked,
  refundableCount,
  onToggle,
  onToggleAll,
}: AnomalyItemsTableProps) {
  const { t } = useTranslation()

  const columns = useMemo<ColumnDef<BillingAnomalyItem>[]>(
    () => [
      {
        id: 'select',
        meta: { className: 'w-10' },
        header: () => <SelectAllHeader />,
        cell: ({ row }) => <SelectCell item={row.original} />,
      },
      {
        id: 'created_at',
        header: () => t('Time'),
        meta: { className: 'whitespace-nowrap' },
        cell: ({ row }) => formatTimestampToDate(row.original.created_at),
      },
      {
        id: 'user',
        header: () => t('User'),
        meta: { className: 'max-w-36 break-all whitespace-normal' },
        cell: ({ row }) =>
          `${row.original.username} (#${row.original.user_id})`,
      },
      {
        id: 'model_name',
        header: () => t('Model'),
        meta: { className: 'max-w-40 break-all whitespace-normal' },
        cell: ({ row }) => row.original.model_name || '-',
      },
      {
        id: 'channel',
        header: () => t('Channel'),
        cell: ({ row }) => `#${row.original.channel}`,
      },
      {
        id: 'tokens',
        header: () => t('Input / Output'),
        meta: { className: 'whitespace-nowrap' },
        cell: ({ row }) =>
          `${row.original.prompt_tokens.toLocaleString()} / ${row.original.completion_tokens.toLocaleString()}`,
      },
      {
        id: 'use_time',
        header: () => t('Duration'),
        cell: ({ row }) => `${row.original.use_time}s`,
      },
      {
        id: 'quota',
        header: () => t('Charged'),
        cell: ({ row }) => formatLogQuota(row.original.quota),
      },
      {
        id: 'anomaly',
        header: () => t('Anomaly type'),
        cell: ({ row }) => <AnomalyCell item={row.original} />,
      },
      {
        id: 'status',
        header: () => t('Status'),
        meta: { className: 'break-words whitespace-normal' },
        cell: ({ row }) => <StatusCell item={row.original} />,
      },
    ],
    [t]
  )
  const pickState = useMemo(
    () => ({ picked, refundableCount, onToggle, onToggleAll }),
    [onToggle, onToggleAll, picked, refundableCount]
  )

  return (
    <PickContext.Provider value={pickState}>
      <LocalDataTable
        data={items}
        columns={columns}
        getRowId={(item) => String(item.log_id)}
        pageSize={50}
        loading={loading}
        emptyTitle={t('No records found')}
        className='max-h-[32rem]'
      />
    </PickContext.Provider>
  )
}
