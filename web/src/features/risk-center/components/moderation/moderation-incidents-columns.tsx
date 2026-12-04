import { type ColumnDef } from '@tanstack/react-table'
import { useTranslation } from 'react-i18next'
import { formatTimestampToDate } from '@/lib/format'
import { DecisionBadge } from '../../lib/shared'
import type { ModerationIncident } from '../../types'

export function useModerationIncidentsColumns(): ColumnDef<ModerationIncident>[] {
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
      accessorKey: 'primary_rule',
      header: t('Rule'),
      meta: { label: t('Rule'), mobileTitle: true },
      cell: ({ row }) => row.original.primary_rule || '—',
      enableHiding: false,
    },
    {
      accessorKey: 'max_category',
      header: t('Category'),
      meta: { label: t('Category') },
      cell: ({ row }) => (
        <span className='font-mono text-xs'>
          {row.original.max_category || '—'}
        </span>
      ),
    },
    {
      accessorKey: 'max_score',
      header: t('Score'),
      meta: { label: t('Score'), className: 'w-20' },
      cell: ({ row }) => (
        <span className='font-mono text-xs'>
          {row.original.max_score?.toFixed(3) ?? '—'}
        </span>
      ),
    },
    {
      accessorKey: 'decision',
      header: t('Decision'),
      meta: { label: t('Decision'), className: 'w-20', mobileBadge: true },
      cell: ({ row }) => <DecisionBadge decision={row.original.decision} />,
    },
    {
      accessorKey: 'username',
      header: t('User'),
      meta: { label: t('User') },
      cell: ({ row }) => row.original.username || '—',
    },
    {
      accessorKey: 'input_summary',
      header: t('Excerpt'),
      meta: { label: t('Excerpt') },
      cell: ({ row }) => (
        <div className='text-muted-foreground max-w-[260px] truncate text-xs'>
          {row.original.input_summary || '—'}
        </div>
      ),
    },
  ]
}
