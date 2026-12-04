import type {
  ColumnFiltersState,
  PaginationState,
  SortingState,
} from '@tanstack/react-table'

/**
 * eflow: 服务端列表骨架（useServerTable / ServerDataTable）的纯逻辑部分：
 * URL 参数名的解析、URL 值与表格状态的互转、以及发给取数函数的查询参数拼装。
 * 不依赖 React，便于用 node:test 直接覆盖。
 */

export type ServerTableSearch = Record<string, unknown>

export type ServerTableFilterKeyConfig = {
  /** 表格列 id，筛选值挂在这一列上 */
  columnId: string
  /** URL 参数名，默认与 columnId 相同 */
  searchKey?: string
  /** 允许多选时 URL 里存数组，否则存单个字符串 */
  multiple?: boolean
}

export type ServerTableDateRangeConfig =
  | boolean
  | { startKey?: string; endKey?: string }

export type ServerTableUrlConfig = {
  /** 同一路由有多张表时用来区分 URL 参数，例如 'subjects' → subjectsPage */
  paramPrefix?: string
  /** 关键字搜索的 URL 参数名；不传表示这张表没有关键字搜索 */
  searchKey?: string
  filters?: ServerTableFilterKeyConfig[]
  /** 时间范围筛选，URL 里存 unix 秒；true 时用 startTime / endTime */
  dateRange?: ServerTableDateRangeConfig
  /** 排序是否写进 URL（参数名 sort / order） */
  urlSorting?: boolean
  /** 页面自管控件用到的其它 URL 参数名 */
  extraKeys?: string[]
}

export type ServerTableFilterKey = {
  columnId: string
  searchKey: string
  multiple: boolean
}

export type ServerTableKeys = {
  pageKey: string
  pageSizeKey: string
  keywordKey: string | null
  startKey: string | null
  endKey: string | null
  sortKey: string | null
  orderKey: string | null
  filters: ServerTableFilterKey[]
  /** name 是页面里用的名字，searchKey 是加了前缀后的 URL 参数名 */
  extra: { name: string; searchKey: string }[]
}

export type ServerTableDateRange = {
  /** unix 秒 */
  start?: number
  /** unix 秒 */
  end?: number
}

export type ServerTableParams = {
  /** 从 1 开始的页码 */
  page: number
  pageSize: number
  /** 关键字搜索，没有时为空串 */
  keyword: string
  /** 列 id → 已选值；没选的列不出现 */
  filters: Record<string, string[]>
  /** unix 秒 */
  startTime?: number
  /** unix 秒 */
  endTime?: number
  sortBy?: string
  sortOrder?: 'asc' | 'desc'
  /** extraKeys 声明的其它 URL 参数，未设置的不出现 */
  extra: Record<string, unknown>
}

/** 给 URL 参数名加前缀：('subjects', 'page') → 'subjectsPage'；无前缀时原样返回 */
export function prefixSearchKey(
  prefix: string | undefined,
  key: string
): string {
  if (!prefix) return key
  return `${prefix}${key.charAt(0).toUpperCase()}${key.slice(1)}`
}

export function resolveServerTableKeys(
  config: ServerTableUrlConfig = {}
): ServerTableKeys {
  const withPrefix = (key: string) => prefixSearchKey(config.paramPrefix, key)
  const dateRange =
    config.dateRange === true ? {} : config.dateRange ? config.dateRange : null

  return {
    pageKey: withPrefix('page'),
    pageSizeKey: withPrefix('pageSize'),
    keywordKey: config.searchKey ? withPrefix(config.searchKey) : null,
    startKey: dateRange ? withPrefix(dateRange.startKey ?? 'startTime') : null,
    endKey: dateRange ? withPrefix(dateRange.endKey ?? 'endTime') : null,
    sortKey: config.urlSorting ? withPrefix('sort') : null,
    orderKey: config.urlSorting ? withPrefix('order') : null,
    filters: (config.filters ?? []).map((filter) => ({
      columnId: filter.columnId,
      searchKey: withPrefix(filter.searchKey ?? filter.columnId),
      multiple: filter.multiple ?? false,
    })),
    extra: (config.extraKeys ?? []).map((name) => ({
      name,
      searchKey: withPrefix(name),
    })),
  }
}

/** URL 里的筛选值 → 表格列筛选用的字符串数组 */
export function readFilterValues(raw: unknown, multiple: boolean): string[] {
  const list = Array.isArray(raw) ? raw : [raw]
  const values = list
    .filter(
      (item) =>
        typeof item === 'string' ||
        typeof item === 'number' ||
        typeof item === 'boolean'
    )
    .map((item) => String(item))
    .filter((item) => item !== '')
  return multiple ? values : values.slice(0, 1)
}

/** 表格列筛选值 → 写进 URL 的值；没有选中时返回 undefined（从 URL 里去掉） */
export function writeFilterValues(
  values: unknown,
  multiple: boolean
): string | string[] | undefined {
  const normalized = readFilterValues(values, true)
  if (normalized.length === 0) return undefined
  return multiple ? normalized : normalized[0]
}

function readUnixSeconds(value: unknown): number | undefined {
  return typeof value === 'number' && Number.isFinite(value) && value > 0
    ? Math.trunc(value)
    : undefined
}

export function readServerTableDateRange(
  search: ServerTableSearch,
  keys: ServerTableKeys
): ServerTableDateRange {
  if (!keys.startKey || !keys.endKey) return {}
  return {
    start: readUnixSeconds(search[keys.startKey]),
    end: readUnixSeconds(search[keys.endKey]),
  }
}

export function getDateRangeSearchPatch(
  range: { start?: Date; end?: Date },
  keys: ServerTableKeys
): ServerTableSearch {
  if (!keys.startKey || !keys.endKey) return {}
  const toSeconds = (date?: Date) =>
    date && !Number.isNaN(date.getTime())
      ? Math.floor(date.getTime() / 1000)
      : undefined
  return {
    [keys.startKey]: toSeconds(range.start),
    [keys.endKey]: toSeconds(range.end),
  }
}

export function readServerTableSorting(
  search: ServerTableSearch,
  keys: ServerTableKeys
): SortingState {
  if (!keys.sortKey || !keys.orderKey) return []
  const id = search[keys.sortKey]
  if (typeof id !== 'string' || id === '') return []
  return [{ id, desc: search[keys.orderKey] !== 'asc' }]
}

export function getSortingSearchPatch(
  sorting: SortingState,
  keys: ServerTableKeys
): ServerTableSearch {
  if (!keys.sortKey || !keys.orderKey) return {}
  const first = sorting[0]
  return {
    [keys.sortKey]: first ? first.id : undefined,
    [keys.orderKey]: first ? (first.desc ? 'desc' : 'asc') : undefined,
  }
}

function isEmptySearchValue(value: unknown): boolean {
  return (
    value === undefined ||
    value === null ||
    value === '' ||
    (Array.isArray(value) && value.length === 0)
  )
}

export function readServerTableExtra(
  search: ServerTableSearch,
  keys: ServerTableKeys
): Record<string, unknown> {
  const extra: Record<string, unknown> = {}
  for (const { name, searchKey } of keys.extra) {
    const value = search[searchKey]
    if (!isEmptySearchValue(value)) extra[name] = value
  }
  return extra
}

/** 把页面里用的名字换成带前缀的 URL 参数名；空值写成 undefined 以便从 URL 去掉 */
export function getExtraSearchPatch(
  patch: Record<string, unknown>,
  keys: ServerTableKeys
): ServerTableSearch {
  const result: ServerTableSearch = {}
  for (const { name, searchKey } of keys.extra) {
    if (!(name in patch)) continue
    const value = patch[name]
    result[searchKey] = isEmptySearchValue(value) ? undefined : value
  }
  return result
}

/** 工具栏「重置」时要清掉的、不归表格列筛选管的 URL 参数（时间范围 + extra） */
export function getAdditionalFiltersResetPatch(
  keys: ServerTableKeys
): ServerTableSearch {
  const patch: ServerTableSearch = { [keys.pageKey]: undefined }
  if (keys.startKey) patch[keys.startKey] = undefined
  if (keys.endKey) patch[keys.endKey] = undefined
  for (const { searchKey } of keys.extra) patch[searchKey] = undefined
  return patch
}

export function hasAdditionalFilters(
  search: ServerTableSearch,
  keys: ServerTableKeys
): boolean {
  const range = readServerTableDateRange(search, keys)
  if (range.start !== undefined || range.end !== undefined) return true
  return keys.extra.some(
    ({ searchKey }) => !isEmptySearchValue(search[searchKey])
  )
}

export function buildServerTableParams(input: {
  pagination: PaginationState
  keyword?: string
  columnFilters?: ColumnFiltersState
  dateRange?: ServerTableDateRange
  sorting?: SortingState
  extra?: Record<string, unknown>
}): ServerTableParams {
  const filters: Record<string, string[]> = {}
  for (const filter of input.columnFilters ?? []) {
    const values = readFilterValues(filter.value, true)
    if (values.length > 0) filters[filter.id] = values
  }
  const sort = input.sorting?.[0]

  return {
    page: Math.max(1, Math.trunc(input.pagination.pageIndex) + 1),
    pageSize: Math.max(1, Math.trunc(input.pagination.pageSize)),
    keyword: (input.keyword ?? '').trim(),
    filters,
    startTime: input.dateRange?.start,
    endTime: input.dateRange?.end,
    sortBy: sort?.id,
    sortOrder: sort ? (sort.desc ? 'desc' : 'asc') : undefined,
    extra: input.extra ?? {},
  }
}

/** 单选筛选取值的小工具：没选时返回 undefined */
export function getSingleFilter(
  params: Pick<ServerTableParams, 'filters'>,
  columnId: string
): string | undefined {
  return params.filters[columnId]?.[0]
}

/**
 * 除页码外的查询条件签名。筛选 / 排序 / 每页条数一变，之前勾选的行就不在视野里了，
 * 骨架据此清空行选择；只翻页时签名不变，选择保留。
 */
export function getServerTableSelectionScope(
  params: ServerTableParams
): string {
  return JSON.stringify({ ...params, page: undefined })
}
