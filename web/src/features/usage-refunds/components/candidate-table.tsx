// eflow: 手动返还的候选项选择表——纯展示，本地分页，勾选和金额通过回调交回。
// 列定义保持稳定（只随语言变化），勾选状态经 context 传给单元格：
// 否则每输入一个字符列定义都会重建，金额输入框被重新挂载而丢失焦点。
import { createContext, useContext, useMemo } from 'react'
import type { ColumnDef } from '@tanstack/react-table'
import { useTranslation } from 'react-i18next'
import {
  formatLogQuota,
  formatTimestampToDate,
  getEditableQuotaStep,
  quotaUnitsToEditableAmount,
} from '@/lib/format'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { refundStatusLabel } from '../lib/refund-labels'
import {
  isAllPicked,
  selectAllPicks,
  setPickAmount,
  togglePick,
  type RefundPicks,
} from '../lib/refund-selection'
import { refundQuotaFromInput, type RefundCandidate } from '../lib/refunds'
import { LocalDataTable } from './local-data-table'

type PickState = {
  eligible: RefundCandidate[]
  picks: RefundPicks
  onPicksChange: (update: (current: RefundPicks) => RefundPicks) => void
}

type CandidateTableProps = PickState & {
  items: RefundCandidate[]
  loading: boolean
}

const PickContext = createContext<PickState>({
  eligible: [],
  picks: {},
  onPicksChange: () => {},
})

function SelectAllHeader() {
  const { t } = useTranslation()
  const { eligible, picks, onPicksChange } = useContext(PickContext)
  return (
    <Checkbox
      aria-label={t('Select all')}
      checked={isAllPicked(picks, eligible)}
      disabled={!eligible.length}
      onCheckedChange={(value) =>
        onPicksChange((current) =>
          selectAllPicks(current, eligible, value === true)
        )
      }
    />
  )
}

function SelectCell({ item }: { item: RefundCandidate }) {
  const { picks, onPicksChange } = useContext(PickContext)
  return (
    <Checkbox
      aria-label={String(item.log_id)}
      checked={item.log_id in picks}
      disabled={item.status !== 'eligible'}
      onCheckedChange={(value) =>
        onPicksChange((current) =>
          togglePick(current, item.log_id, value === true)
        )
      }
    />
  )
}

function AmountCell({ item }: { item: RefundCandidate }) {
  const { t } = useTranslation()
  const { picks, onPicksChange } = useContext(PickContext)
  if (!(item.log_id in picks)) return '-'
  const typed = picks[item.log_id] ?? ''
  const quota = refundQuotaFromInput(item, typed)
  return (
    <div className='flex flex-col gap-1'>
      <Input
        aria-label={t('Return amount')}
        type='number'
        inputMode='decimal'
        min={0}
        step={getEditableQuotaStep()}
        placeholder={String(quotaUnitsToEditableAmount(item.quota))}
        value={typed}
        onChange={(e) =>
          onPicksChange((current) =>
            setPickAmount(current, item.log_id, e.target.value)
          )
        }
        className='w-32'
      />
      <span className='text-muted-foreground text-xs'>
        {quota !== null ? formatLogQuota(quota) : t('Invalid refund amount')}
      </span>
    </div>
  )
}

function StatusCell({ item }: { item: RefundCandidate }) {
  const { t } = useTranslation()
  return (
    <>
      {item.status === 'eligible'
        ? t('Eligible')
        : t('Skipped: {{reason}}', {
            reason: t(refundStatusLabel(item.status)),
          })}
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

export function CandidateTable({
  items,
  loading,
  eligible,
  picks,
  onPicksChange,
}: CandidateTableProps) {
  const { t } = useTranslation()

  const columns = useMemo<ColumnDef<RefundCandidate>[]>(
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
        id: 'model_name',
        header: () => t('Model'),
        meta: { className: 'max-w-40 break-all whitespace-normal' },
        cell: ({ row }) => row.original.model_name || '-',
      },
      {
        id: 'request_id',
        header: () => t('Request ID'),
        meta: { className: 'max-w-48 break-all whitespace-normal' },
        cell: ({ row }) => row.original.request_id || '-',
      },
      {
        id: 'quota',
        header: () => t('Original charge'),
        cell: ({ row }) => formatLogQuota(row.original.quota),
      },
      {
        id: 'amount',
        header: () => t('Return amount'),
        meta: { className: 'min-w-36' },
        cell: ({ row }) => <AmountCell item={row.original} />,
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
    () => ({ eligible, picks, onPicksChange }),
    [eligible, onPicksChange, picks]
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
