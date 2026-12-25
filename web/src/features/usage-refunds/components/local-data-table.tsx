// eflow: 批量返还页的本地数据表。数据是一次请求拿回来的整份结果，
// 分页在前端做（不走服务端分页骨架），表头/骨架屏/空态/分页用公共零件。
import { useState } from 'react'
import {
  flexRender,
  getCoreRowModel,
  getPaginationRowModel,
  useReactTable,
  type ColumnDef,
  type PaginationState,
} from '@tanstack/react-table'
import { cn } from '@/lib/utils'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import {
  ServerPagination,
  TableEmpty,
  TableSkeleton,
  pinnedActionsCell,
  pinnedActionsHead,
} from '@/components/data-table'

const PAGE_SIZE_OPTIONS = [10, 20, 50, 100] as const

type LocalDataTableProps<TData> = {
  data: TData[]
  columns: ColumnDef<TData>[]
  getRowId: (row: TData, index: number) => string
  // 不传则一次显示全部行（用户汇总、历史批次这类需要整体过目的表）。
  pageSize?: number
  loading?: boolean
  // 不传则没有数据时不渲染空态行。
  emptyTitle?: string
  className?: string
  tableClassName?: string
  headerClassName?: string
}

/**
 * 分页状态留在组件内：换一批数据时由调用方换 key 重置回第一页。
 */
export function LocalDataTable<TData>({
  data,
  columns,
  getRowId,
  pageSize,
  loading = false,
  emptyTitle,
  className,
  tableClassName,
  headerClassName,
}: LocalDataTableProps<TData>) {
  const paginated = pageSize !== undefined
  const [pagination, setPagination] = useState<PaginationState>({
    pageIndex: 0,
    pageSize: pageSize ?? Number.MAX_SAFE_INTEGER,
  })
  const table = useReactTable({
    data,
    columns,
    getRowId,
    state: { pagination },
    onPaginationChange: setPagination,
    getCoreRowModel: getCoreRowModel(),
    getPaginationRowModel: paginated ? getPaginationRowModel() : undefined,
    autoResetPageIndex: false,
  })
  const rows = table.getRowModel().rows
  const columnCount = table.getVisibleLeafColumns().length

  return (
    <>
      <div className={cn('overflow-auto', className)}>
        <Table className={tableClassName}>
          <TableHeader className={headerClassName}>
            {table.getHeaderGroups().map((headerGroup) => (
              <TableRow key={headerGroup.id}>
                {headerGroup.headers.map((header) => (
                  <TableHead
                    key={header.id}
                    className={pinnedActionsHead(
                      header.column.id,
                      header.column.columnDef.meta?.className
                    )}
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
              <TableSkeleton table={table} rowCount={8} />
            ) : rows.length === 0 ? (
              emptyTitle !== undefined && (
                <TableEmpty colSpan={columnCount} title={emptyTitle} />
              )
            ) : (
              rows.map((row) => (
                <TableRow key={row.id}>
                  {row.getVisibleCells().map((cell) => (
                    <TableCell
                      key={cell.id}
                      className={pinnedActionsCell(cell.column.id, {
                        className: cell.column.columnDef.meta?.className,
                      })}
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
      {paginated && !loading && (
        <ServerPagination
          table={table}
          total={data.length}
          pageSizeOptions={PAGE_SIZE_OPTIONS}
        />
      )}
    </>
  )
}
