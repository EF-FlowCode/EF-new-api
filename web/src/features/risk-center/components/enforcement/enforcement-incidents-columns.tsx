import { type ColumnDef } from '@tanstack/react-table'
import { useTranslation } from 'react-i18next'
import { formatTimestampToDate } from '@/lib/format'
import { Badge } from '@/components/ui/badge'
import type { EnforcementIncident } from '../../types'

const AUTO_BAN_BADGE_CLASS =
  'border-rose-500/40 bg-rose-500/10 text-rose-600 dark:text-rose-400'
const OTHER_ACTION_BADGE_CLASS =
  'border-amber-500/40 bg-amber-500/10 text-amber-600 dark:text-amber-400'

export function useEnforcementIncidentsColumns(): ColumnDef<EnforcementIncident>[] {
  const { t } = useTranslation()

  return [
    {
      accessorKey: 'created_at',
      header: t('Time'),
      meta: { label: t('Time'), className: 'w-44' },
      cell: ({ row }) => (
        <span className='text-muted-foreground text-xs'>
          {formatTimestampToDate(row.original.created_at)}
        </span>
      ),
    },
    {
      accessorKey: 'source',
      header: t('Source'),
      meta: { label: t('Source'), className: 'w-20' },
      cell: ({ row }) => (
        <span className='font-mono text-xs uppercase'>
          {row.original.source}
        </span>
      ),
    },
    {
      accessorKey: 'user_id',
      header: t('Identifier'),
      meta: { label: t('Identifier'), mobileTitle: true },
      cell: ({ row }) => (
        <span className='font-mono text-xs break-all'>
          {row.original.user_id}
        </span>
      ),
      enableHiding: false,
    },
    {
      accessorKey: 'action',
      header: t('Action'),
      meta: { label: t('Action'), className: 'w-24', mobileBadge: true },
      cell: ({ row }) => (
        <Badge
          variant='outline'
          className={
            row.original.action === 'auto_ban'
              ? AUTO_BAN_BADGE_CLASS
              : OTHER_ACTION_BADGE_CLASS
          }
        >
          {row.original.action}
        </Badge>
      ),
    },
    {
      accessorKey: 'rule_hint',
      header: t('Trigger'),
      meta: { label: t('Trigger') },
      cell: ({ row }) => (
        <span className='text-muted-foreground text-xs'>
          {row.original.rule_hint || '—'}
        </span>
      ),
    },
    {
      accessorKey: 'reason',
      header: t('Reason'),
      meta: { label: t('Reason') },
      cell: ({ row }) => (
        <span className='text-muted-foreground text-xs'>
          {row.original.reason || '—'}
        </span>
      ),
    },
  ]
}
