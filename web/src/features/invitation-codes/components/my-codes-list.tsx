import {
  type ColumnDef,
  flexRender,
  getCoreRowModel,
  useReactTable,
} from '@tanstack/react-table'
import { Copy, Link2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { formatTimestampToDate } from '@/lib/format'
import { Button } from '@/components/ui/button'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import {
  MobileCardList,
  TableEmpty,
  TableSkeleton,
} from '@/components/data-table'
import { getInvitationCodeState } from '../lib'
import type { InvitationCode } from '../types'
import { InvitationCodeStatusBadge } from './invitation-code-status-badge'

type MyCodesListProps = {
  codes: InvitationCode[]
  loading: boolean
  onCopy: (code: string) => void
  onCopyLink: (code: string) => void
}

function formatUses(code: InvitationCode): string {
  return code.max_uses > 0
    ? `${code.used_count} / ${code.max_uses}`
    : `${code.used_count} / ∞`
}

/** 「我的邀请码」列表：一次拉全部、不分页；桌面端表格，手机端卡片 */
export function MyCodesList({
  codes,
  loading,
  onCopy,
  onCopyLink,
}: MyCodesListProps) {
  const { t } = useTranslation()
  const emptyTitle = t('No invitation codes yet')
  const formatExpiry = (code: InvitationCode) =>
    code.expired_time
      ? formatTimestampToDate(code.expired_time)
      : t('Permanent')
  const renderStatus = (code: InvitationCode) => (
    <InvitationCodeStatusBadge
      state={getInvitationCodeState(code, 'disabled-last')}
    />
  )

  const columns: ColumnDef<InvitationCode>[] = [
    {
      accessorKey: 'code',
      header: t('Code'),
      meta: { label: t('Code'), mobileTitle: true },
      cell: ({ row }) => <span className='font-mono'>{row.original.code}</span>,
    },
    {
      id: 'status',
      header: t('Status'),
      meta: { label: t('Status'), mobileBadge: true },
      cell: ({ row }) => renderStatus(row.original),
    },
    {
      id: 'uses',
      header: t('Uses'),
      meta: { label: t('Uses') },
      cell: ({ row }) => (
        <span className='tabular-nums'>{formatUses(row.original)}</span>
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
      accessorKey: 'expired_time',
      header: t('Expires'),
      meta: { label: t('Expires') },
      cell: ({ row }) => (
        <span className='text-muted-foreground text-xs'>
          {formatExpiry(row.original)}
        </span>
      ),
    },
    {
      id: 'actions',
      header: t('Actions'),
      meta: { label: t('Actions'), className: 'text-right' },
      cell: ({ row }) => (
        <>
          <Button
            type='button'
            variant='ghost'
            size='sm'
            onClick={() => onCopy(row.original.code)}
          >
            <Copy className='mr-1 h-3.5 w-3.5' />
            {t('Copy')}
          </Button>
          <Button
            type='button'
            variant='ghost'
            size='sm'
            onClick={() => onCopyLink(row.original.code)}
          >
            <Link2 className='mr-1 h-3.5 w-3.5' />
            {t('Link')}
          </Button>
        </>
      ),
    },
  ]

  const table = useReactTable({
    data: codes,
    columns,
    getRowId: (code) => String(code.id),
    getCoreRowModel: getCoreRowModel(),
  })
  const rows = table.getRowModel().rows

  return (
    <>
      <div className='sm:hidden'>
        <MobileCardList
          table={table}
          isLoading={loading}
          emptyTitle={emptyTitle}
          renderRow={({ original: code }) => (
            <article className='space-y-3 py-1.5'>
              <div className='flex items-start justify-between gap-3'>
                <code className='min-w-0 font-mono text-sm font-medium break-all'>
                  {code.code}
                </code>
                <div className='shrink-0'>{renderStatus(code)}</div>
              </div>
              <div className='grid grid-cols-2 gap-x-4 gap-y-3 text-sm'>
                <div>
                  <div className='text-muted-foreground text-xs'>
                    {t('Uses')}
                  </div>
                  <div className='mt-0.5 tabular-nums'>{formatUses(code)}</div>
                </div>
                <div>
                  <div className='text-muted-foreground text-xs'>
                    {t('Expires')}
                  </div>
                  <div className='mt-0.5 text-xs'>{formatExpiry(code)}</div>
                </div>
                <div className='col-span-2'>
                  <div className='text-muted-foreground text-xs'>
                    {t('Created')}
                  </div>
                  <div className='mt-0.5 text-xs'>
                    {formatTimestampToDate(code.created_time)}
                  </div>
                </div>
              </div>
              <div className='grid grid-cols-2 gap-2'>
                <Button
                  type='button'
                  variant='outline'
                  size='sm'
                  onClick={() => onCopy(code.code)}
                >
                  <Copy className='mr-1 h-3.5 w-3.5' />
                  {t('Copy')}
                </Button>
                <Button
                  type='button'
                  variant='outline'
                  size='sm'
                  onClick={() => onCopyLink(code.code)}
                >
                  <Link2 className='mr-1 h-3.5 w-3.5' />
                  {t('Link')}
                </Button>
              </div>
            </article>
          )}
        />
      </div>

      <div className='bg-card hidden overflow-hidden rounded-xl border sm:block'>
        <Table>
          <TableHeader>
            {table.getHeaderGroups().map((headerGroup) => (
              <TableRow key={headerGroup.id}>
                {headerGroup.headers.map((header) => (
                  <TableHead
                    key={header.id}
                    className={header.column.columnDef.meta?.className}
                  >
                    {flexRender(
                      header.column.columnDef.header,
                      header.getContext()
                    )}
                  </TableHead>
                ))}
              </TableRow>
            ))}
          </TableHeader>
          <TableBody>
            {loading ? (
              <TableSkeleton table={table} rowCount={3} />
            ) : rows.length === 0 ? (
              <TableEmpty colSpan={columns.length} title={emptyTitle} />
            ) : (
              rows.map((row) => (
                <TableRow key={row.id}>
                  {row.getVisibleCells().map((cell) => (
                    <TableCell
                      key={cell.id}
                      className={cell.column.columnDef.meta?.className}
                    >
                      {flexRender(
                        cell.column.columnDef.cell,
                        cell.getContext()
                      )}
                    </TableCell>
                  ))}
                </TableRow>
              ))
            )}
          </TableBody>
        </Table>
      </div>
    </>
  )
}
