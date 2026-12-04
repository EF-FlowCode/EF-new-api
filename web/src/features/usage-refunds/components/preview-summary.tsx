// eflow: 返还批次的汇总区——条数/金额/状态、批次号、日志待投递提示、按用户汇总表。
import { useMemo } from 'react'
import type { ColumnDef } from '@tanstack/react-table'
import { useTranslation } from 'react-i18next'
import { formatLogQuota } from '@/lib/format'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import type { RefundView } from '../lib/refunds'
import { LocalDataTable } from './local-data-table'

type RefundUser = RefundView['users'][number]

type PreviewSummaryProps = {
  view: RefundView
  busy: boolean
  onRefresh: () => void
}

export function PreviewSummary({ view, busy, onRefresh }: PreviewSummaryProps) {
  const { t } = useTranslation()

  const stats = [
    [t('Eligible'), `${view.count} / ${view.items.length}`],
    [t('Skipped'), String(view.items.length - view.count)],
    [t('Amount'), formatLogQuota(view.quota)],
    [
      t('Status'),
      t(view.status === 'executed' ? 'Balance returned' : 'Preview'),
    ],
  ] as const

  const columns = useMemo<ColumnDef<RefundUser>[]>(
    () => [
      {
        id: 'username',
        header: () => t('Username'),
        meta: { className: 'break-all whitespace-normal' },
        cell: ({ row }) => (
          <>
            {row.original.username}{' '}
            <span className='text-muted-foreground'>
              #{row.original.user_id}
            </span>
          </>
        ),
      },
      {
        id: 'count',
        header: () => t('Count'),
        meta: { className: 'w-24 text-end tabular-nums' },
        cell: ({ row }) => row.original.count,
      },
      {
        id: 'quota',
        header: () => t('Amount'),
        meta: { className: 'w-36 text-end tabular-nums' },
        cell: ({ row }) => formatLogQuota(row.original.quota),
      },
    ],
    [t]
  )

  return (
    <>
      <dl className='grid grid-cols-2 gap-3 sm:grid-cols-4'>
        {stats.map(([label, value]) => (
          <div key={label} className='rounded-md border px-3 py-2'>
            <dt className='text-muted-foreground text-xs'>{label}</dt>
            <dd className='mt-1 text-sm font-semibold tabular-nums'>{value}</dd>
          </div>
        ))}
      </dl>
      <div className='text-muted-foreground font-mono text-xs break-all'>
        {view.id}
      </div>
      {view.logs_pending > 0 && (
        <Alert>
          <AlertDescription>
            {t('Balance returned; user logs pending delivery')}
            <Button variant='link' disabled={busy} onClick={onRefresh}>
              {t('Refresh')}
            </Button>
          </AlertDescription>
        </Alert>
      )}
      <LocalDataTable
        data={view.users}
        columns={columns}
        getRowId={(user) => String(user.user_id)}
        className='max-h-56 rounded-md border'
        headerClassName='bg-background sticky top-0'
      />
    </>
  )
}
