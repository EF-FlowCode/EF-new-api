import { type ColumnDef } from '@tanstack/react-table'
import { LockOpen, RotateCcw } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { formatTimestampToDate } from '@/lib/format'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { USER_STATUS } from '@/features/users/constants'
import { isEnforcementBanned } from '../../lib/shared-utils'
import type { EnforcementCounter } from '../../types'
import type { EnforcementRowAction } from './enforcement-action-dialog'

const BANNED_BADGE_CLASS =
  'border-rose-500/40 bg-rose-500/10 text-rose-600 dark:text-rose-400'
const NEUTRAL_BADGE_CLASS =
  'border-muted-foreground/40 bg-muted/40 text-muted-foreground'

type EnforcementCountersColumnsOptions = {
  /** 正在提交操作的用户 id，对应行的按钮禁用 */
  busyId: number | null
  onAction: (action: EnforcementRowAction, counter: EnforcementCounter) => void
}

export function useEnforcementCountersColumns(
  options: EnforcementCountersColumnsOptions
): ColumnDef<EnforcementCounter>[] {
  const { busyId, onAction } = options
  const { t } = useTranslation()

  return [
    {
      accessorKey: 'id',
      header: t('Identifier'),
      meta: { label: t('Identifier'), mobileTitle: true },
      enableHiding: false,
    },
    {
      accessorKey: 'username',
      header: t('User'),
      meta: { label: t('User') },
      cell: ({ row }) => row.original.username || '—',
    },
    {
      id: 'status',
      header: t('Status'),
      meta: { label: t('Status'), className: 'w-28', mobileBadge: true },
      cell: ({ row }) => {
        const counter = row.original
        if (isEnforcementBanned(counter)) {
          return (
            <Badge variant='outline' className={BANNED_BADGE_CLASS}>
              {t('Auto-banned')}
            </Badge>
          )
        }
        return (
          <Badge variant='outline' className={NEUTRAL_BADGE_CLASS}>
            {counter.status === USER_STATUS.DISABLED
              ? t('Disabled')
              : t('Normal')}
          </Badge>
        )
      },
    },
    {
      accessorKey: 'enforcement_hit_count_risk',
      header: t('Risk hits'),
      meta: { label: t('Risk hits') },
    },
    {
      accessorKey: 'enforcement_hit_count_moderation',
      header: t('Moderation hits'),
      meta: { label: t('Moderation hits') },
    },
    {
      accessorKey: 'enforcement_last_hit_at',
      header: t('Last action'),
      meta: { label: t('Last action'), className: 'w-44' },
      cell: ({ row }) => (
        <span className='text-muted-foreground text-xs'>
          {formatTimestampToDate(row.original.enforcement_last_hit_at)}
        </span>
      ),
    },
    {
      id: 'actions',
      header: t('Actions'),
      meta: { label: t('Actions'), className: 'w-36' },
      cell: ({ row }) => {
        const counter = row.original
        const disabled = busyId === counter.id
        // 被自动封禁的行只给“解除封禁”：它本身就会清零计数；单独重置计数会把
        // 自动封禁时间一起清掉，账号却仍是禁用的，这一行还会从列表里消失。
        if (isEnforcementBanned(counter)) {
          return (
            <Button
              size='sm'
              variant='outline'
              disabled={disabled}
              onClick={() => onAction('unban', counter)}
            >
              <LockOpen className='mr-1.5 h-3 w-3' />
              {t('Unban')}
            </Button>
          )
        }
        return (
          <Button
            size='sm'
            variant='outline'
            disabled={disabled}
            onClick={() => onAction('reset', counter)}
          >
            <RotateCcw className='mr-1.5 h-3 w-3' />
            {t('Reset counter')}
          </Button>
        )
      },
      enableHiding: false,
    },
  ]
}
