import { type ColumnDef } from '@tanstack/react-table'
import { useTranslation } from 'react-i18next'
import { formatTimestampToDate } from '@/lib/format'
import { cn } from '@/lib/utils'
import { Badge } from '@/components/ui/badge'
import { getInvitationCodeState } from '../lib'
import type { InvitationCode } from '../types'
import { DataTableRowActions } from './data-table-row-actions'
import { InvitationCodeStatusBadge } from './invitation-code-status-badge'

export function useInvitationCodesColumns(): ColumnDef<InvitationCode>[] {
  const { t } = useTranslation()

  return [
    {
      accessorKey: 'id',
      header: 'ID',
      meta: { label: 'ID', className: 'w-16' },
      cell: ({ row }) => <span className='font-mono'>{row.original.id}</span>,
    },
    {
      accessorKey: 'name',
      header: t('Name'),
      meta: { label: t('Name') },
      cell: ({ row }) => row.original.name || '—',
    },
    {
      accessorKey: 'code',
      header: t('Code'),
      meta: { label: t('Code'), mobileTitle: true },
      cell: ({ row }) => (
        <Badge variant='outline' className='font-mono'>
          {row.original.code}
        </Badge>
      ),
      enableHiding: false,
    },
    {
      id: 'status',
      accessorFn: (record) => getInvitationCodeState(record, 'disabled-first'),
      header: t('Status'),
      meta: { label: t('Status'), className: 'w-24', mobileBadge: true },
      cell: ({ row }) => (
        <InvitationCodeStatusBadge
          state={getInvitationCodeState(row.original, 'disabled-first')}
        />
      ),
    },
    {
      id: 'uses',
      accessorFn: (record) => record.used_count,
      header: t('Uses'),
      meta: { label: t('Uses'), className: 'w-24' },
      cell: ({ row }) => (
        <span className='font-mono text-xs'>
          {row.original.used_count}/
          {row.original.max_uses === 0 ? '∞' : row.original.max_uses}
        </span>
      ),
    },
    {
      accessorKey: 'owner_user_id',
      header: t('Owner'),
      meta: { label: t('Owner'), className: 'w-20' },
      cell: ({ row }) => (
        <span className='font-mono'>
          {row.original.owner_user_id === 0 ? '—' : row.original.owner_user_id}
        </span>
      ),
    },
    {
      accessorKey: 'created_by',
      header: t('Creator'),
      meta: { label: t('Creator'), className: 'w-20' },
      cell: ({ row }) => (
        <span className='font-mono'>{row.original.created_by}</span>
      ),
    },
    {
      accessorKey: 'is_admin',
      header: t('Source'),
      meta: { label: t('Source'), className: 'w-20' },
      cell: ({ row }) => (
        <Badge
          variant='outline'
          className={cn(
            'font-normal',
            row.original.is_admin
              ? 'border-blue-500/40 bg-blue-500/10 text-blue-600 dark:text-blue-400'
              : 'border-cyan-500/40 bg-cyan-500/10 text-cyan-600 dark:text-cyan-400'
          )}
        >
          {row.original.is_admin ? t('Admin') : t('User')}
        </Badge>
      ),
    },
    {
      accessorKey: 'created_time',
      header: t('Created'),
      meta: { label: t('Created'), className: 'w-44' },
      cell: ({ row }) => (
        <span className='text-muted-foreground text-xs'>
          {formatTimestampToDate(row.original.created_time)}
        </span>
      ),
    },
    {
      accessorKey: 'expired_time',
      header: t('Expires'),
      meta: { label: t('Expires'), className: 'w-44' },
      cell: ({ row }) => (
        <span className='text-muted-foreground text-xs'>
          {row.original.expired_time === 0
            ? t('Never')
            : formatTimestampToDate(row.original.expired_time)}
        </span>
      ),
    },
    {
      id: 'actions',
      header: t('Actions'),
      meta: { label: t('Actions'), className: 'w-44' },
      cell: ({ row }) => <DataTableRowActions record={row.original} />,
      enableHiding: false,
    },
  ]
}
