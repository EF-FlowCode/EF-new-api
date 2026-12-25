import { useEffect, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { useSearch, useNavigate } from '@tanstack/react-router'
import {
  type SortingState,
  type RowSelectionState,
  type VisibilityState,
  flexRender,
  getCoreRowModel,
  getFacetedRowModel,
  getFacetedUniqueValues,
  getFilteredRowModel,
  getPaginationRowModel,
  useReactTable,
} from '@tanstack/react-table'
import { useMediaQuery } from '@/hooks'
import { Database } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { formatQuota } from '@/lib/format'
import { cn } from '@/lib/utils'
import { useTableUrlState, type NavigateFn } from '@/hooks/use-table-url-state'
import {
  Empty,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from '@/components/ui/empty'
import { Skeleton } from '@/components/ui/skeleton'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import {
  DISABLED_ROW_DESKTOP,
  DISABLED_ROW_MOBILE,
  DataTablePagination,
  DataTableToolbar,
  TableSkeleton,
  TableEmpty,
  pinnedActionsCell,
  pinnedActionsHead,
} from '@/components/data-table'
import { PageFooterPortal } from '@/components/layout'
import { StatusBadge } from '@/components/status-badge'
import { getApiKeys, searchApiKeys } from '../api'
import {
  API_KEY_STATUS,
  API_KEY_STATUS_OPTIONS,
  API_KEY_STATUSES,
  ERROR_MESSAGES,
} from '../constants'
import { buildTokenSearchKeyword } from '../lib/search-keyword'
import { getApiKeyStatus } from '../lib/status'
import { type ApiKey } from '../types'
import { ApiKeyCell, UnlimitedQuotaBadge } from './api-keys-cells'
import { useApiKeysColumns } from './api-keys-columns'
import { ApiKeysPrimaryButtons } from './api-keys-primary-buttons'
import { useApiKeys } from './api-keys-provider'
import { DataTableBulkActions } from './data-table-bulk-actions'
import { DataTableRowActions } from './data-table-row-actions'

// eflow: 宽松读取 search，兼容 /keys 与潜在管理端引用。

function isDisabledApiKeyRow(apiKey: ApiKey) {
  return getApiKeyStatus(apiKey) !== API_KEY_STATUS.ENABLED
}

function ApiKeysMobileSkeleton() {
  return (
    <div className='divide-border overflow-hidden rounded-lg border'>
      {Array.from({ length: 5 }).map((_, index) => (
        <div
          key={index}
          className='space-y-2 border-b px-3 py-2.5 last:border-b-0'
        >
          <div className='flex items-center justify-between'>
            <Skeleton className='h-4 w-32' />
            <Skeleton className='h-5 w-16 rounded-full' />
          </div>
          <div className='flex items-center justify-between gap-3'>
            <Skeleton className='h-7 w-44' />
            <Skeleton className='h-8 w-16' />
          </div>
          <Skeleton className='h-3 w-28' />
        </div>
      ))}
    </div>
  )
}

function ApiKeysMobileList({
  table,
  isLoading,
}: {
  table: ReturnType<typeof useReactTable<ApiKey>>
  isLoading: boolean
}) {
  const { t } = useTranslation()
  const rows = table.getRowModel().rows

  if (isLoading) return <ApiKeysMobileSkeleton />

  if (!rows.length) {
    return (
      <div className='rounded-lg border p-8'>
        <Empty className='border-none p-0'>
          <EmptyHeader>
            <EmptyMedia variant='icon'>
              <Database className='size-6' />
            </EmptyMedia>
            <EmptyTitle>{t('No API Keys Found')}</EmptyTitle>
            <EmptyDescription>
              {t(
                'No API keys available. Create your first API key to get started.'
              )}
            </EmptyDescription>
          </EmptyHeader>
        </Empty>
      </div>
    )
  }

  return (
    <div className='divide-border overflow-hidden rounded-lg border'>
      {rows.map((row) => {
        const apiKey = row.original
        const statusConfig = API_KEY_STATUSES[getApiKeyStatus(apiKey)]
        const total = apiKey.used_quota + apiKey.remain_quota

        return (
          <div
            key={row.id}
            className={cn(
              'bg-card space-y-2.5 border-b px-3 py-2.5 last:border-b-0',
              isDisabledApiKeyRow(apiKey) && DISABLED_ROW_MOBILE
            )}
          >
            <div className='flex items-start justify-between gap-3'>
              <div className='min-w-0'>
                <div className='truncate text-sm font-semibold'>
                  {apiKey.name}
                </div>
                <div className='text-muted-foreground text-[11px]'>
                  {t('API Key')}
                </div>
              </div>
              {statusConfig && (
                <StatusBadge
                  label={t(statusConfig.label)}
                  variant={statusConfig.variant}
                  showDot={statusConfig.showDot}
                  copyable={false}
                />
              )}
            </div>

            <div className='flex min-w-0 items-center justify-between gap-2'>
              <div className='min-w-0 flex-1 [&_button:first-child]:max-w-full [&_button:first-child]:truncate [&_button:first-child]:px-0'>
                <ApiKeyCell apiKey={apiKey} />
              </div>
              <DataTableRowActions row={row} />
            </div>

            <div className='flex items-center justify-between gap-2 text-xs'>
              <span className='text-muted-foreground'>{t('Quota')}</span>
              {apiKey.unlimited_quota ? (
                <UnlimitedQuotaBadge used={apiKey.used_quota} />
              ) : (
                <span className='font-medium tabular-nums'>
                  {formatQuota(apiKey.remain_quota)}
                  <span className='text-muted-foreground font-normal'>
                    {' / '}
                    {formatQuota(total)}
                  </span>
                </span>
              )}
            </div>
          </div>
        )
      })}
    </div>
  )
}

export function ApiKeysTable() {
  const { t } = useTranslation()
  const { refreshTrigger } = useApiKeys()
  const columns = useApiKeysColumns()
  const isMobile = useMediaQuery('(max-width: 640px)')
  const [sorting, setSorting] = useState<SortingState>([])
  const [columnVisibility, setColumnVisibility] = useState<VisibilityState>({})
  const routeSearch = useSearch({ strict: false })

  const {
    globalFilter,
    onGlobalFilterChange,
    columnFilters,
    onColumnFiltersChange,
    pagination,
    onPaginationChange,
    ensurePageInRange,
  } = useTableUrlState({
    search: routeSearch,
    navigate: useNavigate() as unknown as NavigateFn,
    pagination: { defaultPage: 1, defaultPageSize: 20 },
    globalFilter: { enabled: true, key: 'filter' },
    columnFilters: [{ columnId: 'status', searchKey: 'status', type: 'array' }],
  })

  // 后端 model.NewTokenSortOptions 白名单：id / name / remain_quota / created_time
  const sortBy = sorting[0]?.id
  const sortOrder: 'asc' | 'desc' | undefined = sorting[0]
    ? sorting[0].desc
      ? 'desc'
      : 'asc'
    : undefined

  // 状态由后端筛选，分页和总数才对得上
  const statusFilter = (
    columnFilters.find((filter) => filter.id === 'status')?.value as
      | string[]
      | undefined
  )?.[0]

  // Selection belongs to the current page and query, including browser back /
  // forward navigation. Clear during render so an old selection is never
  // actionable for a frame, and does not return when revisiting a previous page.
  const selectionScope = JSON.stringify([
    routeSearch,
    pagination,
    globalFilter,
    columnFilters,
    sorting,
    refreshTrigger,
  ])
  const [selection, setSelection] = useState<{
    scope: string
    rows: RowSelectionState
  }>({ scope: selectionScope, rows: {} })
  if (selection.scope !== selectionScope) {
    setSelection({ scope: selectionScope, rows: {} })
  }
  const rowSelection = selection.scope === selectionScope ? selection.rows : {}

  // Fetch data with React Query
  const { data, isLoading, isFetching, isPlaceholderData, isError } = useQuery({
    queryKey: [
      'keys',
      pagination.pageIndex + 1,
      pagination.pageSize,
      globalFilter,
      statusFilter,
      sortBy,
      sortOrder,
      refreshTrigger,
    ],
    queryFn: async () => {
      // If there's a global filter, use search
      const search = buildTokenSearchKeyword(globalFilter ?? '')

      if (search.keyword) {
        const searchParams = {
          p: pagination.pageIndex + 1,
          size: pagination.pageSize,
          status: statusFilter,
          sort_by: sortBy,
          sort_order: sortOrder,
        }
        let result = await searchApiKeys({
          ...searchParams,
          keyword: search.keyword,
        })
        // 后端对令牌数超过上限的用户禁止带 % 的模糊搜索；前端自己包的通配符被拒绝时，
        // 退回后端默认的按名称全等匹配，而不是让这类用户完全搜不了。
        if (!result.success && search.wrapped) {
          result = await searchApiKeys({
            ...searchParams,
            keyword: search.exact,
          })
        }
        if (!result.success) {
          toast.error(result.message || t(ERROR_MESSAGES.SEARCH_FAILED))
          return { items: [], total: 0 }
        }
        return {
          items: result.data?.items || [],
          total: result.data?.total || 0,
        }
      }

      // Otherwise use pagination
      const result = await getApiKeys({
        p: pagination.pageIndex + 1,
        size: pagination.pageSize,
        status: statusFilter,
        sort_by: sortBy,
        sort_order: sortOrder,
      })

      if (!result.success) {
        toast.error(result.message || t(ERROR_MESSAGES.LOAD_FAILED))
        return { items: [], total: 0 }
      }

      return {
        items: result.data?.items || [],
        total: result.data?.total || 0,
      }
    },
    placeholderData: (previousData) => previousData,
  })

  const apiKeys = data?.items || []
  const selectionDisabled = isFetching || isPlaceholderData || isError

  const table = useReactTable({
    data: apiKeys,
    columns,
    state: {
      sorting,
      columnVisibility,
      rowSelection,
      columnFilters,
      globalFilter,
      pagination,
    },
    getRowId: (row) => String(row.id),
    enableRowSelection: !selectionDisabled,
    onRowSelectionChange: (updater) => {
      setSelection((previous) => {
        const rows = previous.scope === selectionScope ? previous.rows : {}
        const next = typeof updater === 'function' ? updater(rows) : updater
        // Clearing never targets a key, so it stays available while the page
        // is stale; any other change waits for the current data.
        if (selectionDisabled && Object.keys(next).length > 0) return previous
        return { scope: selectionScope, rows: next }
      })
    },
    onSortingChange: setSorting,
    onColumnVisibilityChange: setColumnVisibility,
    // 关键词和状态都已在服务端匹配并分页，这里不再对当前页做二次过滤。
    manualFiltering: true,
    getCoreRowModel: getCoreRowModel(),
    getFilteredRowModel: getFilteredRowModel(),
    getPaginationRowModel: getPaginationRowModel(),
    getFacetedRowModel: getFacetedRowModel(),
    getFacetedUniqueValues: getFacetedUniqueValues(),
    onPaginationChange,
    onGlobalFilterChange,
    onColumnFiltersChange,
    manualPagination: true,
    manualSorting: true,
    pageCount: Math.ceil((data?.total || 0) / pagination.pageSize),
  })

  const pageCount = table.getPageCount()
  useEffect(() => {
    ensurePageInRange(pageCount)
  }, [pageCount, ensurePageInRange])

  return (
    <>
      <div className='space-y-3 sm:space-y-4'>
        <div className='flex flex-col gap-2 sm:flex-row sm:items-start sm:justify-between'>
          <ApiKeysPrimaryButtons />
          <div className='min-w-0 sm:flex sm:justify-end'>
            <DataTableToolbar
              table={table}
              searchMode='manual'
              searchPlaceholder={t('Filter by name or key...')}
              filters={[
                {
                  columnId: 'status',
                  title: t('Status'),
                  options: API_KEY_STATUS_OPTIONS,
                  singleSelect: true,
                },
              ]}
            />
          </div>
        </div>
        {isMobile ? (
          <div inert={selectionDisabled || undefined} aria-busy={isFetching}>
            <ApiKeysMobileList table={table} isLoading={isLoading} />
          </div>
        ) : (
          <div
            inert={selectionDisabled || undefined}
            aria-busy={isFetching}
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
                        className={pinnedActionsHead(header.column.id)}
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
                  <TableSkeleton table={table} keyPrefix='api-keys-skeleton' />
                ) : table.getRowModel().rows.length === 0 ? (
                  <TableEmpty
                    colSpan={columns.length}
                    title={t('No API Keys Found')}
                    description={t(
                      'No API keys available. Create your first API key to get started.'
                    )}
                  />
                ) : (
                  table.getRowModel().rows.map((row) => (
                    <TableRow
                      key={row.id}
                      data-state={row.getIsSelected() && 'selected'}
                      className={cn(
                        isDisabledApiKeyRow(row.original) &&
                          DISABLED_ROW_DESKTOP
                      )}
                    >
                      {row.getVisibleCells().map((cell) => (
                        <TableCell
                          key={cell.id}
                          className={pinnedActionsCell(cell.column.id, {
                            disabled: isDisabledApiKeyRow(row.original),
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
        )}
        {!isMobile && (
          <DataTableBulkActions table={table} disabled={selectionDisabled} />
        )}
      </div>
      <PageFooterPortal>
        <DataTablePagination table={table} />
      </PageFooterPortal>
    </>
  )
}
