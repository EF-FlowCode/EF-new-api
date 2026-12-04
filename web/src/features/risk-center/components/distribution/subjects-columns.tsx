import { type ColumnDef } from '@tanstack/react-table'
import { LockOpen } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { formatTimestampToDate } from '@/lib/format'
import { Button } from '@/components/ui/button'
import { StatusBadge } from '../../lib/shared'
import { canUnblockSubject, riskScopeLabel } from '../../lib/shared-utils'
import type { RiskSubject } from '../../types'

type SubjectsColumnsOptions = {
  /** 正在解封的行 id，对应按钮禁用 */
  unblockingId: number | null
  onUnblock: (subject: RiskSubject) => void
}

/** scope / status 两列的 id 同时是工具栏下拉筛选挂靠的列 */
export function useSubjectsColumns(
  options: SubjectsColumnsOptions
): ColumnDef<RiskSubject>[] {
  const { unblockingId, onUnblock } = options
  const { t } = useTranslation()

  return [
    {
      id: 'scope',
      accessorFn: (subject) => subject.subject_type,
      header: t('Scope'),
      meta: { label: t('Scope'), className: 'w-20' },
      cell: ({ row }) => (
        <span className='text-xs whitespace-nowrap'>
          {t(riskScopeLabel(row.original.subject_type))}
        </span>
      ),
    },
    {
      accessorKey: 'subject_id',
      header: t('Identifier'),
      meta: { label: t('Identifier'), mobileTitle: true },
      cell: ({ row }) => (
        <span className='font-mono text-xs break-all'>
          {row.original.subject_id}
        </span>
      ),
      enableHiding: false,
    },
    {
      accessorKey: 'username',
      header: t('User'),
      meta: { label: t('User') },
      cell: ({ row }) => row.original.username || '—',
    },
    {
      // 同一个主体在不同分组下各有一行，封禁与解封都按分组计
      accessorKey: 'group',
      header: t('Group'),
      meta: { label: t('Group') },
      cell: ({ row }) => (
        <span className='text-xs break-all'>{row.original.group || '—'}</span>
      ),
    },
    {
      accessorKey: 'status',
      header: t('Status'),
      meta: { label: t('Status'), className: 'w-24', mobileBadge: true },
      cell: ({ row }) => <StatusBadge status={row.original.status} />,
    },
    {
      accessorKey: 'risk_score',
      header: t('Score'),
      meta: { label: t('Score'), className: 'w-20' },
      cell: ({ row }) => (
        <span className='font-mono text-xs'>{row.original.risk_score}</span>
      ),
    },
    {
      accessorKey: 'rule_hit_count_24h',
      header: t('Hits 24h'),
      meta: { label: t('Hits 24h'), className: 'w-20' },
      cell: ({ row }) => (
        <span className='font-mono text-xs'>
          {row.original.rule_hit_count_24h}
        </span>
      ),
    },
    {
      accessorKey: 'last_incident_at',
      header: t('Last hit'),
      meta: { label: t('Last hit'), className: 'w-44' },
      cell: ({ row }) => (
        <span className='text-muted-foreground text-xs'>
          {formatTimestampToDate(row.original.last_incident_at)}
        </span>
      ),
    },
    {
      id: 'actions',
      header: t('Actions'),
      meta: { label: t('Actions'), className: 'w-32' },
      cell: ({ row }) => {
        const subject = row.original
        // 只有正被封禁的行才有可做的操作
        if (!canUnblockSubject(subject)) return null
        return (
          <Button
            size='sm'
            variant='outline'
            disabled={unblockingId === subject.id}
            onClick={() => onUnblock(subject)}
          >
            <LockOpen className='mr-1.5 h-3 w-3' />
            {t('Unblock')}
          </Button>
        )
      },
      enableHiding: false,
    },
  ]
}
