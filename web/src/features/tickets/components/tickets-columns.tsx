import { type ColumnDef } from '@tanstack/react-table'
import { useTranslation } from 'react-i18next'
import { formatTimestampToDate } from '@/lib/format'
import { Checkbox } from '@/components/ui/checkbox'
import { DataTableColumnHeader } from '@/components/data-table'
import type { TicketStaffState } from '../hooks/use-ticket-staff'
import { TICKET_STATUS_META } from '../lib/ticket-utils'
import type { Ticket, TicketStatus } from '../types'
import { TicketAssigneeCell } from './ticket-assignee'
import {
  TicketPriorityBadge,
  TicketStatusBadge,
  TicketTypeBadge,
} from './ticket-badges'

type TicketsColumnsOptions = {
  /** 管理 / 客服侧才有勾选列，用于批量操作 */
  selectable: boolean
  /** 管理 / 客服侧才显示「用户」列 */
  showUser: boolean
  /** 管理 / 客服侧传入负责人列表，显示「指派给」列（含认领 / 指派快捷操作）；用户侧不传 */
  staff?: TicketStaffState
}

/**
 * 工单列表的列定义。可排序列的 id 就是后端 order_by 的取值
 * （id / status / priority / created_time / updated_time），其余列不可排序。
 */
export function useTicketsColumns(
  options: TicketsColumnsOptions
): ColumnDef<Ticket>[] {
  const { selectable, showUser, staff } = options
  const { t } = useTranslation()

  // 后端的排序白名单里没有负责人，这一列不可排序
  const assigneeColumn: ColumnDef<Ticket> | null = staff
    ? {
        id: 'assignee',
        accessorFn: (ticket) => ticket.assignee_id ?? 0,
        header: t('Assigned to'),
        meta: { label: t('Assigned to'), className: 'w-48' },
        cell: ({ row }) => (
          <TicketAssigneeCell ticket={row.original} staff={staff} />
        ),
        enableSorting: false,
      }
    : null

  const selectColumn: ColumnDef<Ticket> = {
    id: 'select',
    meta: { label: t('Select'), className: 'w-10' },
    header: ({ table }) => (
      <Checkbox
        aria-label={t('Select all on this page')}
        checked={
          table.getIsAllPageRowsSelected() ||
          (table.getIsSomePageRowsSelected() && 'indeterminate')
        }
        onCheckedChange={(value) =>
          table.toggleAllPageRowsSelected(value === true)
        }
      />
    ),
    cell: ({ row }) => (
      // 整格都拦住点击，勾选时不会顺带进详情
      <div className='-m-2 p-2' onClick={(event) => event.stopPropagation()}>
        <Checkbox
          aria-label={t('Select ticket')}
          checked={row.getIsSelected()}
          onCheckedChange={(value) => row.toggleSelected(value === true)}
        />
      </div>
    ),
    enableSorting: false,
    enableHiding: false,
  }

  const userColumn: ColumnDef<Ticket> = {
    id: 'username',
    accessorFn: (ticket) => ticket.username || ticket.user_id,
    header: t('User'),
    meta: { label: t('User'), className: 'w-32' },
    cell: ({ row }) => (
      <span className='font-mono text-xs'>
        {row.original.username || `#${row.original.user_id}`}
      </span>
    ),
    enableSorting: false,
  }

  return [
    ...(selectable ? [selectColumn] : []),
    {
      accessorKey: 'id',
      header: ({ column }) => (
        <DataTableColumnHeader column={column} title={t('ID')} />
      ),
      meta: { label: t('ID'), className: 'w-20' },
      cell: ({ row }) => <span className='font-mono'>{row.original.id}</span>,
      enableHiding: false,
    },
    {
      accessorKey: 'subject',
      header: t('Subject'),
      // 占满其余列剩下的宽度，放不下时折成两行
      meta: { label: t('Subject'), className: 'w-full' },
      cell: ({ row }) => (
        <div
          className='line-clamp-2 min-w-48 wrap-anywhere whitespace-normal'
          title={row.original.subject}
        >
          {row.original.subject}
        </div>
      ),
      enableSorting: false,
      enableHiding: false,
    },
    {
      accessorKey: 'type',
      header: t('Type'),
      meta: { label: t('Type'), className: 'w-24' },
      cell: ({ row }) => <TicketTypeBadge ticket={row.original} />,
      enableSorting: false,
    },
    {
      accessorKey: 'status',
      header: ({ column }) => (
        <DataTableColumnHeader column={column} title={t('Status')} />
      ),
      meta: { label: t('Status'), className: 'w-28' },
      cell: ({ row }) =>
        TICKET_STATUS_META[row.original.status as TicketStatus] ? (
          <TicketStatusBadge ticket={row.original} />
        ) : (
          <span className='text-muted-foreground text-xs'>—</span>
        ),
    },
    {
      accessorKey: 'priority',
      header: ({ column }) => (
        <DataTableColumnHeader column={column} title={t('Priority')} />
      ),
      meta: { label: t('Priority'), className: 'w-28' },
      cell: ({ row }) => <TicketPriorityBadge ticket={row.original} />,
    },
    ...(showUser ? [userColumn] : []),
    ...(assigneeColumn ? [assigneeColumn] : []),
    {
      accessorKey: 'created_time',
      header: ({ column }) => (
        <DataTableColumnHeader column={column} title={t('Created')} />
      ),
      meta: { label: t('Created'), className: 'w-44' },
      cell: ({ row }) => (
        <span className='text-muted-foreground text-xs'>
          {formatTimestampToDate(row.original.created_time)}
        </span>
      ),
    },
    {
      accessorKey: 'updated_time',
      header: ({ column }) => (
        <DataTableColumnHeader column={column} title={t('Updated')} />
      ),
      meta: { label: t('Updated'), className: 'w-44' },
      cell: ({ row }) => (
        <span className='text-muted-foreground text-xs'>
          {formatTimestampToDate(row.original.updated_time)}
        </span>
      ),
    },
  ]
}
