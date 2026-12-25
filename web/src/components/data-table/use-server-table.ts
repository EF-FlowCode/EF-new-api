import { useCallback, useEffect, useMemo, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import {
  type ColumnDef,
  getCoreRowModel,
  type OnChangeFn,
  type Row,
  type RowSelectionState,
  type SortingState,
  type Table,
  useReactTable,
  type VisibilityState,
} from '@tanstack/react-table'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { getRequestErrorMessage } from '@/lib/api'
import { type NavigateFn, useTableUrlState } from '@/hooks/use-table-url-state'
import { getServerPaginationMeta } from './server-pagination-state'
import {
  buildServerTableParams,
  getAdditionalFiltersResetPatch,
  getDateRangeSearchPatch,
  getExtraSearchPatch,
  getServerTableSelectionScope,
  getSortingSearchPatch,
  hasAdditionalFilters,
  readFilterValues,
  readServerTableDateRange,
  readServerTableExtra,
  readServerTableSorting,
  resolveServerTableKeys,
  type ServerTableDateRange,
  type ServerTableDateRangeConfig,
  type ServerTableKeys,
  type ServerTableParams,
  type ServerTableSearch,
  type ServerTableUrlConfig,
  writeFilterValues,
} from './server-table-state'
import { useColumnVisibility } from './use-column-visibility'

const EMPTY_SELECTION: RowSelectionState = {}
const EMPTY_SORTING: SortingState = []

export type ServerTableFilterOption = {
  label: string
  value: string
  icon?: React.ComponentType<{ className?: string }>
  iconNode?: React.ReactNode
  count?: number
}

export type ServerTableFilter = {
  /** 表格里必须有同 id 的列，筛选按钮才会显示 */
  columnId: string
  title: string
  options: ServerTableFilterOption[]
  /** URL 参数名，默认与 columnId 相同 */
  searchKey?: string
  /** 允许多选（URL 里存数组）；默认单选（URL 里存字符串） */
  multiple?: boolean
}

export type ServerTableResult<TData> = {
  items: TData[]
  total: number
}

export type UseServerTableOptions<TData> = {
  /** 查询 key 前缀；影响取数范围的页面级条件（视角、角色等）也放进来 */
  queryKey: readonly unknown[]
  /** 取数函数：收到已整理好的分页 / 筛选 / 排序参数，返回当前页与总数 */
  queryFn: (
    params: ServerTableParams,
    signal: AbortSignal
  ) => Promise<ServerTableResult<TData>>
  columns: ColumnDef<TData>[]
  /** 路由的 search 与 navigate：route.useSearch() / route.useNavigate() */
  search: ServerTableSearch
  navigate: NavigateFn
  /** 同一路由多张表时区分 URL 参数，例如 'subjects' → subjectsPage / subjectsPageSize */
  paramPrefix?: string
  defaultPageSize?: number
  /** 关键字搜索写进 URL 的参数名（如 'filter'）；不传则没有关键字搜索 */
  searchKey?: string
  /** 下拉筛选 */
  filters?: ServerTableFilter[]
  /** 时间范围筛选（URL 里存 unix 秒）；true 时参数名为 startTime / endTime */
  dateRange?: ServerTableDateRangeConfig
  /** 页面自管筛选控件用到的其它 URL 参数名，值经 extra / setExtra 读写 */
  extraKeys?: string[]
  /** 服务端排序：'url' 把排序写进 URL（sort / order），'state' 只存在组件里；不传则不可排序 */
  sorting?: 'url' | 'state'
  defaultSorting?: SortingState
  /** 行选择（配合带勾选框的 select 列与批量操作） */
  enableRowSelection?: boolean | ((row: Row<TData>) => boolean)
  /** 行的稳定 id；启用行选择时务必提供，否则翻页后会把别页同位置的行当成已选 */
  getRowId?: (row: TData) => string
  /** 默认隐藏的列：{ columnId: false } */
  initialColumnVisibility?: VisibilityState
  /** 传了就把用户的列显隐记在本机，如 'topup-history' */
  columnVisibilityKey?: string
  /** 取数失败时的兜底提示文案 */
  errorMessage?: string
  enabled?: boolean
}

export type ServerTableController<TData> = {
  table: Table<TData>
  items: TData[]
  total: number
  /** 当前生效的查询参数（与传给 queryFn 的一致） */
  params: ServerTableParams
  /** 首次加载（还没有任何数据可显示） */
  isLoading: boolean
  /** 正在请求（含翻页 / 改筛选时的后台刷新） */
  isFetching: boolean
  isError: boolean
  error: unknown
  /** 重新请求当前页，写操作成功后调用 */
  refresh: () => Promise<void>
  keys: ServerTableKeys
  filters: ServerTableFilter[]
  hasKeywordSearch: boolean
  hasDateRange: boolean
  dateRange: ServerTableDateRange
  setDateRange: (range: { start?: Date; end?: Date }) => void
  /** extraKeys 对应的当前 URL 值 */
  extra: Record<string, unknown>
  /** 修改 extraKeys 对应的 URL 值，并回到第一页 */
  setExtra: (patch: Record<string, unknown>) => void
  /** 时间范围或 extra 里有生效的筛选（供工具栏显示「重置」） */
  hasAdditionalFilters: boolean
  resetAdditionalFilters: () => void
}

export function useServerTable<TData>(
  options: UseServerTableOptions<TData>
): ServerTableController<TData> {
  const {
    queryKey,
    queryFn,
    columns,
    search,
    navigate,
    paramPrefix,
    defaultPageSize = 20,
    searchKey,
    filters = [],
    dateRange: dateRangeConfig,
    extraKeys,
    sorting: sortingMode,
    defaultSorting,
    enableRowSelection = false,
    getRowId,
    initialColumnVisibility,
    columnVisibilityKey,
    errorMessage,
    enabled = true,
  } = options
  const { t } = useTranslation()

  // 调用方的筛选配置通常是内联数组，按内容而不是按引用判断是否变化
  const urlConfigSignature = JSON.stringify({
    paramPrefix,
    searchKey,
    filters: filters.map(({ columnId, searchKey: key, multiple }) => ({
      columnId,
      searchKey: key,
      multiple,
    })),
    dateRange: dateRangeConfig,
    urlSorting: sortingMode === 'url',
    extraKeys,
  } satisfies ServerTableUrlConfig)
  const keys = useMemo(
    () =>
      resolveServerTableKeys(
        JSON.parse(urlConfigSignature) as ServerTableUrlConfig
      ),
    [urlConfigSignature]
  )

  const columnFilterConfigs = useMemo(
    () =>
      keys.filters.map((filter) => ({
        columnId: filter.columnId,
        searchKey: filter.searchKey,
        type: 'array' as const,
        serialize: (value: unknown) =>
          writeFilterValues(value, filter.multiple),
        deserialize: (value: unknown) =>
          readFilterValues(value, filter.multiple),
      })),
    [keys]
  )

  const {
    globalFilter,
    onGlobalFilterChange,
    columnFilters,
    onColumnFiltersChange,
    pagination,
    onPaginationChange,
    ensurePageInRange,
  } = useTableUrlState({
    search,
    navigate,
    pagination: {
      pageKey: keys.pageKey,
      pageSizeKey: keys.pageSizeKey,
      defaultPage: 1,
      defaultPageSize,
    },
    globalFilter: {
      enabled: keys.keywordKey !== null,
      key: keys.keywordKey ?? undefined,
    },
    columnFilters: columnFilterConfigs,
  })

  /** 改 URL 里的筛选类参数并回到第一页 */
  const patchSearch = useCallback(
    (patch: ServerTableSearch) => {
      navigate({
        search: (previous) => ({
          ...previous,
          [keys.pageKey]: undefined,
          ...patch,
        }),
      })
    },
    [keys.pageKey, navigate]
  )

  // defaultSorting 通常是内联数组，只在初始时读取一次，保证引用稳定
  const [initialSorting] = useState<SortingState>(defaultSorting ?? [])
  const [localSorting, setLocalSorting] = useState<SortingState>(initialSorting)
  const urlSorting = useMemo(
    () => readServerTableSorting(search, keys),
    [search, keys]
  )
  const sorting = useMemo<SortingState>(() => {
    if (!sortingMode) return EMPTY_SORTING
    if (sortingMode === 'state') return localSorting
    return urlSorting.length > 0 ? urlSorting : initialSorting
  }, [sortingMode, localSorting, urlSorting, initialSorting])
  const onSortingChange: OnChangeFn<SortingState> = (updater) => {
    const next = typeof updater === 'function' ? updater(sorting) : updater
    if (sortingMode === 'url') {
      patchSearch(getSortingSearchPatch(next, keys))
      return
    }
    setLocalSorting(next)
    patchSearch({})
  }

  const dateRange = useMemo(
    () => readServerTableDateRange(search, keys),
    [search, keys]
  )
  const extra = useMemo(
    () => readServerTableExtra(search, keys),
    [search, keys]
  )

  const params = useMemo(
    () =>
      buildServerTableParams({
        pagination,
        keyword: globalFilter,
        columnFilters,
        dateRange,
        sorting,
        extra,
      }),
    [pagination, globalFilter, columnFilters, dateRange, sorting, extra]
  )

  // queryFn 由页面传入、通常是内联函数；影响取数范围的条件由页面放进 queryKey
  const query = useQuery({
    queryKey: [...queryKey, params],
    queryFn: ({ signal }) => queryFn(params, signal),
    placeholderData: (previousData) => previousData,
    enabled,
    // 列表请求失败直接提示并显示错误态，不静默重试，也不跳整页 500
    retry: false,
    meta: { handlesServerError: true },
  })
  const { error, errorUpdatedAt, refetch } = query

  useEffect(() => {
    if (!error) return
    toast.error(
      getRequestErrorMessage(error, errorMessage ?? t('Failed to load'))
    )
    // errorUpdatedAt 变化代表又失败了一次，需要再次提示
  }, [error, errorUpdatedAt, errorMessage, t])

  const items = useMemo(
    () => (query.isError ? [] : (query.data?.items ?? [])),
    [query.isError, query.data]
  )
  const total = query.isError ? 0 : (query.data?.total ?? 0)
  const { pageCount } = getServerPaginationMeta(total, pagination)

  // 行选择按「除页码外的查询条件」归属：只翻页保留，筛选 / 排序 / 每页条数一变就清空
  const selectionScope = getServerTableSelectionScope(params)
  const [selection, setSelection] = useState<{
    scope: string
    value: RowSelectionState
  }>({ scope: selectionScope, value: EMPTY_SELECTION })
  const rowSelection =
    selection.scope === selectionScope ? selection.value : EMPTY_SELECTION
  const onRowSelectionChange: OnChangeFn<RowSelectionState> = (updater) => {
    setSelection((previous) => {
      const current =
        previous.scope === selectionScope ? previous.value : EMPTY_SELECTION
      return {
        scope: selectionScope,
        value: typeof updater === 'function' ? updater(current) : updater,
      }
    })
  }

  const [columnVisibility, setColumnVisibility] = useColumnVisibility(
    columnVisibilityKey,
    initialColumnVisibility
  )

  const table = useReactTable({
    data: items,
    columns,
    state: {
      sorting,
      columnVisibility,
      rowSelection,
      columnFilters,
      globalFilter,
      pagination,
    },
    getRowId: getRowId ? (row) => getRowId(row) : undefined,
    enableRowSelection,
    enableSorting: Boolean(sortingMode),
    onRowSelectionChange,
    onSortingChange,
    onColumnVisibilityChange: setColumnVisibility,
    onPaginationChange,
    onGlobalFilterChange,
    onColumnFiltersChange,
    getCoreRowModel: getCoreRowModel(),
    manualPagination: true,
    manualFiltering: true,
    manualSorting: true,
    pageCount,
    rowCount: Math.max(0, total),
  })

  useEffect(() => {
    ensurePageInRange(pageCount)
  }, [ensurePageInRange, pageCount])

  const refresh = useCallback(async () => {
    await refetch()
  }, [refetch])

  const setDateRange = useCallback(
    (range: { start?: Date; end?: Date }) => {
      patchSearch(getDateRangeSearchPatch(range, keys))
    },
    [keys, patchSearch]
  )
  const setExtra = useCallback(
    (patch: Record<string, unknown>) => {
      patchSearch(getExtraSearchPatch(patch, keys))
    },
    [keys, patchSearch]
  )
  const resetAdditionalFilters = useCallback(() => {
    patchSearch(getAdditionalFiltersResetPatch(keys))
  }, [keys, patchSearch])

  return {
    table,
    items,
    total,
    params,
    isLoading: query.isLoading,
    isFetching: query.isFetching,
    isError: query.isError,
    error,
    refresh,
    keys,
    filters,
    hasKeywordSearch: keys.keywordKey !== null,
    hasDateRange: keys.startKey !== null,
    dateRange,
    setDateRange,
    extra,
    setExtra,
    hasAdditionalFilters: hasAdditionalFilters(search, keys),
    resetAdditionalFilters,
  }
}
