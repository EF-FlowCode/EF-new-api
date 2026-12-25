import {
  flexRender,
  type Row,
  type Table as TableInstance,
} from '@tanstack/react-table'
import { useMediaQuery } from '@/hooks'
import { RefreshCw } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { getRequestErrorMessage } from '@/lib/api'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { CompactDateTimeRangePicker } from '@/components/compact-date-time-range-picker'
import { ErrorState } from '@/components/error-state'
import { PageFooterPortal } from '@/components/layout'
import { DebouncedSearchInput } from './debounced-search-input'
import { MobileCardList } from './mobile-card-list'
import { pinnedActionsCell, pinnedActionsHead } from './pinned-actions'
import { ServerPagination } from './server-pagination'
import { TableEmpty } from './table-empty'
import { TableSkeleton } from './table-skeleton'
import { DataTableToolbar } from './toolbar'
import type { ServerTableController } from './use-server-table'

type ServerDataTableProps<TData> = {
  /** useServerTable 的返回值 */
  controller: ServerTableController<TData>
  /** 关键字搜索框的占位文案（useServerTable 传了 searchKey 时才有搜索框） */
  searchPlaceholder?: string
  /** 页面需要组合查询时替换默认工具栏。 */
  toolbar?: React.ReactNode
  /** 工具栏上方的视图切换（如「全部 / 仅自己」） */
  viewSwitcher?: React.ReactNode
  /** 工具栏里的自定义筛选控件，值用 controller.extra / setExtra 读写 */
  toolbarFilters?: React.ReactNode
  /** 工具栏右侧的自定义操作 */
  toolbarActions?: React.ReactNode
  /** 在工具栏右侧显示刷新按钮 */
  showRefresh?: boolean
  emptyTitle?: string
  emptyDescription?: string
  /** 点击整行（如打开详情）。行内按钮需自行 stopPropagation */
  onRowClick?: (row: TData) => void
  /** 桌面端表格行的附加 class（如禁用态用 DISABLED_ROW_DESKTOP） */
  getRowClassName?: (row: TData) => string | undefined
  /** 移动端卡片行的附加 class（如禁用态用 DISABLED_ROW_MOBILE） */
  getMobileRowClassName?: (row: TData) => string | undefined
  /** 自定义移动端卡片内容；不传则按列 meta（mobileTitle / mobileBadge / mobileHidden）生成 */
  renderMobileCard?: (row: Row<TData>) => React.ReactNode
  /** 批量操作条（内部用 DataTableBulkActions），仅桌面端显示 */
  bulkActions?: (table: TableInstance<TData>) => React.ReactNode
  /** 分页放在页面底栏（默认）、紧跟表格下方（嵌在 tab / 卡片里时用），或不显示 */
  pagination?: 'footer' | 'inline' | 'none'
  pageSizeOptions?: readonly number[]
  showJumpToPage?: boolean
  className?: string
}

/**
 * eflow: 服务端列表骨架的渲染部分。与 useServerTable 配套：
 * 工具栏（搜索 / 下拉筛选 / 时间范围 / 列显隐）、桌面表格、移动端卡片、
 * 骨架屏 / 空状态 / 错误态、分页全部在这里，页面只需要声明列和筛选项。
 */
export function ServerDataTable<TData>(props: ServerDataTableProps<TData>) {
  const {
    controller,
    searchPlaceholder,
    viewSwitcher,
    toolbarFilters,
    toolbarActions,
    showRefresh = false,
    emptyTitle,
    emptyDescription,
    onRowClick,
    getRowClassName,
    getMobileRowClassName,
    renderMobileCard,
    bulkActions,
    pagination = 'footer',
    pageSizeOptions,
    showJumpToPage,
    className,
  } = props
  const { t } = useTranslation()
  const isMobile = useMediaQuery('(max-width: 767px)')
  const { table, total, isLoading, isFetching, isError, error } = controller
  const rows = table.getRowModel().rows
  const columnCount = Math.max(1, table.getVisibleLeafColumns().length)

  const dateRangeFilter = controller.hasDateRange ? (
    <CompactDateTimeRangePicker
      start={
        controller.dateRange.start
          ? new Date(controller.dateRange.start * 1000)
          : undefined
      }
      end={
        controller.dateRange.end
          ? new Date(controller.dateRange.end * 1000)
          : undefined
      }
      onChange={controller.setDateRange}
      className='h-9 w-full sm:h-8 sm:w-auto'
    />
  ) : null
  const additionalFilters =
    dateRangeFilter || toolbarFilters ? (
      <div className='flex flex-col gap-2 sm:flex-row sm:items-center'>
        {dateRangeFilter}
        {toolbarFilters}
      </div>
    ) : undefined

  const actions =
    showRefresh || toolbarActions ? (
      <>
        {toolbarActions}
        {showRefresh && (
          <Button
            variant='outline'
            size='sm'
            className='h-9 sm:h-8'
            onClick={() => void controller.refresh()}
          >
            <RefreshCw
              className={cn('size-3.5', isFetching && 'animate-spin')}
            />
            <span className='hidden sm:inline'>{t('Refresh')}</span>
          </Button>
        )}
      </>
    ) : undefined

  const errorState = isError ? (
    <ErrorState
      title={t('Failed to load')}
      description={getRequestErrorMessage(error, '') || undefined}
      onRetry={() => void controller.refresh()}
    />
  ) : null

  const paginationNode =
    pagination === 'none' ? null : (
      <ServerPagination
        table={table}
        total={total}
        loading={isFetching}
        pageSizeOptions={pageSizeOptions}
        showJumpToPage={showJumpToPage}
      />
    )

  return (
    <>
      <div className={cn('space-y-3 sm:space-y-4', className)}>
        {viewSwitcher}
        {props.toolbar ?? (
          <DataTableToolbar
            table={table}
            customSearch={
              controller.hasKeywordSearch ? (
                <DebouncedSearchInput
                  value={String(table.getState().globalFilter ?? '')}
                  onCommit={(value) => table.setGlobalFilter(value)}
                  placeholder={searchPlaceholder ?? t('Search...')}
                  className='h-9 min-w-0 flex-1 sm:h-8 sm:max-w-64 sm:min-w-40'
                />
              ) : null
            }
            filters={controller.filters.map((filter) => ({
              columnId: filter.columnId,
              title: filter.title,
              options: filter.options,
              singleSelect: !filter.multiple,
            }))}
            additionalSearch={additionalFilters}
            hasAdditionalFilters={controller.hasAdditionalFilters}
            onReset={controller.resetAdditionalFilters}
            actions={actions}
          />
        )}
        {isMobile ? (
          errorState ? (
            <div className='rounded-lg border'>{errorState}</div>
          ) : (
            <MobileCardList
              table={table}
              isLoading={isLoading}
              emptyTitle={emptyTitle}
              emptyDescription={emptyDescription}
              getRowClassName={
                getMobileRowClassName
                  ? (row) => getMobileRowClassName(row.original)
                  : undefined
              }
              renderRow={renderMobileCard}
              onRowClick={
                onRowClick ? (row) => onRowClick(row.original) : undefined
              }
            />
          )
        ) : (
          <>
            <div
              className={cn(
                'overflow-hidden rounded-md border transition-opacity duration-150',
                isFetching && !isLoading && 'pointer-events-none opacity-50'
              )}
            >
              <Table>
                <TableHeader>
                  {table.getHeaderGroups().map((headerGroup) => (
                    <TableRow key={headerGroup.id}>
                      {headerGroup.headers.map((header) => (
                        <TableHead
                          key={header.id}
                          colSpan={header.colSpan}
                          className={pinnedActionsHead(
                            header.column.id,
                            header.column.columnDef.meta?.className
                          )}
                        >
                          {header.isPlaceholder
                            ? null
                            : flexRender(
                                header.column.columnDef.header,
                                header.getContext()
                              )}
                        </TableHead>
                      ))}
                    </TableRow>
                  ))}
                </TableHeader>
                <TableBody>
                  {isLoading ? (
                    <TableSkeleton table={table} />
                  ) : errorState ? (
                    <TableRow>
                      <TableCell colSpan={columnCount} className='p-0'>
                        {errorState}
                      </TableCell>
                    </TableRow>
                  ) : rows.length === 0 ? (
                    <TableEmpty
                      colSpan={columnCount}
                      title={emptyTitle}
                      description={emptyDescription}
                    />
                  ) : (
                    rows.map((row) => (
                      <TableRow
                        key={row.id}
                        data-state={row.getIsSelected() && 'selected'}
                        className={cn(
                          onRowClick && 'cursor-pointer',
                          getRowClassName?.(row.original)
                        )}
                        onClick={
                          onRowClick
                            ? () => onRowClick(row.original)
                            : undefined
                        }
                      >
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
            {bulkActions?.(table)}
          </>
        )}
        {pagination === 'inline' && paginationNode}
      </div>
      {pagination === 'footer' && (
        <PageFooterPortal>{paginationNode}</PageFooterPortal>
      )}
    </>
  )
}
