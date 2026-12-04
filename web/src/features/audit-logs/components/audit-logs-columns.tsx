import { type ColumnDef } from '@tanstack/react-table'
import { useTranslation } from 'react-i18next'
import { formatTimestampToDate } from '@/lib/format'
import { cn } from '@/lib/utils'
import { Badge } from '@/components/ui/badge'
import type { AuditLog } from '../api'
import {
  auditActionLabel,
  auditAuthMethodLabel,
  auditCategoryLabel,
} from '../lib/audit-labels'

const RESULT_BADGE_CLASS = {
  success:
    'border-emerald-500/40 bg-emerald-500/10 text-emerald-600 dark:text-emerald-400',
  failed: 'border-rose-500/40 bg-rose-500/10 text-rose-600 dark:text-rose-400',
}

/** showUser：管理员看全站记录时才有「用户」列，只看自己时不显示 */
export function useAuditLogsColumns(showUser: boolean): ColumnDef<AuditLog>[] {
  const { t } = useTranslation()

  const userColumn: ColumnDef<AuditLog> = {
    id: 'username',
    accessorFn: (log) => log.username || `#${log.user_id}`,
    header: t('User'),
    meta: { label: t('User'), className: 'w-32' },
    cell: ({ row }) => (
      <span className='font-mono text-xs'>
        {row.original.username || `#${row.original.user_id}`}
      </span>
    ),
  }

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
    ...(showUser ? [userColumn] : []),
    {
      accessorKey: 'category',
      header: t('Category'),
      meta: { label: t('Category'), className: 'w-32' },
      cell: ({ row }) => (
        <span className='text-sm'>
          {auditCategoryLabel(row.original.category, t)}
        </span>
      ),
    },
    {
      id: 'event',
      accessorFn: (log) => log.action,
      header: t('Event'),
      meta: { label: t('Event'), mobileTitle: true },
      cell: ({ row }) => (
        <span className='text-sm'>{auditActionLabel(row.original, t)}</span>
      ),
      enableHiding: false,
    },
    {
      id: 'result',
      accessorFn: (log) => (log.success ? 'success' : 'failed'),
      header: t('Result'),
      meta: { label: t('Result'), className: 'w-24', mobileBadge: true },
      cell: ({ row }) => (
        <Badge
          variant='outline'
          className={cn(
            'font-normal',
            row.original.success
              ? RESULT_BADGE_CLASS.success
              : RESULT_BADGE_CLASS.failed
          )}
        >
          {row.original.success ? t('Success') : t('Failed')}
        </Badge>
      ),
    },
    {
      accessorKey: 'auth_method',
      header: t('Authentication'),
      meta: { label: t('Authentication'), className: 'w-32' },
      cell: ({ row }) => (
        <span className='text-muted-foreground text-xs'>
          {auditAuthMethodLabel(row.original.auth_method, t)}
        </span>
      ),
    },
    {
      accessorKey: 'ip',
      header: 'IP',
      meta: { label: 'IP', className: 'w-36' },
      cell: ({ row }) => (
        <span className='font-mono text-xs'>{row.original.ip || '—'}</span>
      ),
    },
  ]
}
