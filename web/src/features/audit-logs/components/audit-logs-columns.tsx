import { type ColumnDef } from '@tanstack/react-table'
import { useTranslation } from 'react-i18next'
import { formatTimestampToDate } from '@/lib/format'
import { cn } from '@/lib/utils'
import { Badge } from '@/components/ui/badge'
import type { AuditLog, AuditScope } from '../api'
import {
  auditActionLabel,
  auditAuthMethodLabel,
  auditCategoryLabel,
  auditSelfActionLabel,
  describeDevice,
} from '../lib/audit-labels'

const RESULT_BADGE_CLASS = {
  success:
    'border-emerald-500/40 bg-emerald-500/10 text-emerald-600 dark:text-emerald-400',
  failed: 'border-rose-500/40 bg-rose-500/10 text-rose-600 dark:text-rose-400',
}

/** all：管理员看全站，带「用户」「认证方式」；self：只看自己，改为显示设备 */
export function useAuditLogsColumns(scope: AuditScope): ColumnDef<AuditLog>[] {
  const { t } = useTranslation()
  const self = scope === 'self'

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

  const authColumn: ColumnDef<AuditLog> = {
    accessorKey: 'auth_method',
    header: t('Authentication'),
    meta: { label: t('Authentication'), className: 'w-32' },
    cell: ({ row }) => (
      <span className='text-muted-foreground text-xs'>
        {auditAuthMethodLabel(row.original.auth_method, t)}
      </span>
    ),
  }

  const deviceColumn: ColumnDef<AuditLog> = {
    id: 'device',
    accessorFn: (log) => describeDevice(log.user_agent),
    header: t('Device'),
    meta: { label: t('Device'), className: 'w-44' },
    cell: ({ row }) => (
      <span className='text-muted-foreground text-xs wrap-anywhere whitespace-normal'>
        {describeDevice(row.original.user_agent)}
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
    ...(self ? [] : [userColumn]),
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
        <span className='text-sm wrap-anywhere whitespace-normal'>
          {self
            ? auditSelfActionLabel(row.original, t)
            : auditActionLabel(row.original, t)}
        </span>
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
    ...(self ? [] : [authColumn]),
    {
      accessorKey: 'ip',
      header: 'IP',
      meta: { label: 'IP', className: 'w-36' },
      cell: ({ row }) => (
        <span className='font-mono text-xs wrap-anywhere whitespace-normal'>
          {row.original.ip || '—'}
        </span>
      ),
    },
    ...(self ? [deviceColumn] : []),
  ]
}
