import { useNavigate, useSearch } from '@tanstack/react-router'
import type { ColumnDef } from '@tanstack/react-table'
import { Copy, Link2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { formatTimestampToDate } from '@/lib/format'
import { useCopyToClipboard } from '@/hooks/use-copy-to-clipboard'
import { Button } from '@/components/ui/button'
import {
  ServerDataTable,
  getSingleFilter,
  useServerTable,
} from '@/components/data-table'
import { fetchMyInvitationCodes } from '../api'
import { getInvitationCodeState, MY_INVITATION_CODES_QUERY_KEY } from '../lib'
import type { InvitationCode } from '../types'
import { InvitationCodeStatusBadge } from './invitation-code-status-badge'

function registerLink(code: string): string {
  return `${window.location.origin}/register?invitation_code=${encodeURIComponent(code)}`
}

/** 「我的邀请码」列表。接口一次返回全部，筛选和分页在取数函数里做 */
export function MyCodesList() {
  const { t } = useTranslation()
  // hook 内部已经 toast，无需再手动提示
  const { copyToClipboard } = useCopyToClipboard()

  const columns: ColumnDef<InvitationCode>[] = [
    {
      accessorKey: 'code',
      header: t('Invitation code'),
      meta: { label: t('Invitation code'), mobileTitle: true },
      cell: ({ row }) => (
        <span className='font-mono break-all whitespace-normal'>
          {row.original.code}
        </span>
      ),
      enableHiding: false,
    },
    {
      id: 'status',
      accessorFn: (code) => getInvitationCodeState(code, 'disabled-last'),
      header: t('Status'),
      meta: { label: t('Status'), mobileBadge: true },
      cell: ({ row }) => (
        <InvitationCodeStatusBadge
          state={getInvitationCodeState(row.original, 'disabled-last')}
        />
      ),
    },
    {
      id: 'uses',
      accessorFn: (code) => code.used_count,
      header: t('Uses'),
      meta: { label: t('Uses') },
      cell: ({ row }) => (
        <span className='tabular-nums'>
          {row.original.used_count} /{' '}
          {row.original.max_uses > 0 ? row.original.max_uses : '∞'}
        </span>
      ),
    },
    {
      accessorKey: 'expired_time',
      header: t('Expires'),
      meta: { label: t('Expires') },
      cell: ({ row }) => (
        <span className='text-muted-foreground text-xs'>
          {row.original.expired_time
            ? formatTimestampToDate(row.original.expired_time)
            : t('Permanent')}
        </span>
      ),
    },
    {
      accessorKey: 'created_time',
      header: t('Created'),
      meta: { label: t('Created') },
      cell: ({ row }) => (
        <span className='text-muted-foreground text-xs'>
          {formatTimestampToDate(row.original.created_time)}
        </span>
      ),
    },
    {
      id: 'actions',
      header: t('Actions'),
      meta: { label: t('Actions') },
      cell: ({ row }) => (
        <div className='flex flex-wrap gap-2'>
          <Button
            type='button'
            variant='outline'
            size='sm'
            onClick={() => void copyToClipboard(row.original.code)}
          >
            <Copy className='size-3.5' />
            {t('Copy')}
          </Button>
          <Button
            type='button'
            variant='outline'
            size='sm'
            onClick={() =>
              void copyToClipboard(registerLink(row.original.code))
            }
          >
            <Link2 className='size-3.5' />
            {t('Copy Link')}
          </Button>
        </div>
      ),
      enableHiding: false,
    },
  ]

  const controller = useServerTable<InvitationCode>({
    queryKey: [...MY_INVITATION_CODES_QUERY_KEY, 'list'],
    queryFn: async (params, signal) => {
      const status = getSingleFilter(params, 'status')
      const codes = (await fetchMyInvitationCodes(signal)).filter(
        (code) =>
          !status || getInvitationCodeState(code, 'disabled-last') === status
      )
      const start = (params.page - 1) * params.pageSize
      return {
        items: codes.slice(start, start + params.pageSize),
        total: codes.length,
      }
    },
    columns,
    search: useSearch({ strict: false }),
    navigate: useNavigate() as never,
    filters: [
      {
        columnId: 'status',
        title: t('Status'),
        options: [
          { value: 'active', label: t('Active') },
          { value: 'exhausted', label: t('Exhausted') },
          { value: 'expired', label: t('Expired') },
          { value: 'disabled', label: t('Disabled') },
        ],
      },
    ],
    getRowId: (code) => String(code.id),
    columnVisibilityKey: 'my-invitation-codes',
    errorMessage: t('Failed to load invitation codes'),
  })
  const filtered = Object.keys(controller.params.filters).length > 0

  return (
    <ServerDataTable
      controller={controller}
      emptyTitle={
        filtered ? t('No matching results') : t('No invitation codes yet')
      }
      emptyDescription={
        filtered
          ? t('Try a different keyword or filter.')
          : t('Codes you generate appear here.')
      }
    />
  )
}
