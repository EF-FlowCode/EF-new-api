import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import {
  buildServerTableParams,
  getAdditionalFiltersResetPatch,
  getDateRangeSearchPatch,
  getExtraSearchPatch,
  getServerTableSelectionScope,
  getSingleFilter,
  getSortingSearchPatch,
  hasAdditionalFilters,
  prefixSearchKey,
  readFilterValues,
  readServerTableDateRange,
  readServerTableExtra,
  readServerTableSorting,
  resolveServerTableKeys,
  writeFilterValues,
} from './server-table-state'

describe('server table URL keys', () => {
  it('uses plain keys when no prefix is configured', () => {
    assert.deepEqual(
      resolveServerTableKeys({
        searchKey: 'filter',
        filters: [{ columnId: 'status' }],
        dateRange: true,
        urlSorting: true,
        extraKeys: ['owner'],
      }),
      {
        pageKey: 'page',
        pageSizeKey: 'pageSize',
        keywordKey: 'filter',
        startKey: 'startTime',
        endKey: 'endTime',
        sortKey: 'sort',
        orderKey: 'order',
        filters: [{ columnId: 'status', searchKey: 'status', multiple: false }],
        extra: [{ name: 'owner', searchKey: 'owner' }],
      }
    )
  })

  it('prefixes every key so several tables can share one route', () => {
    assert.equal(prefixSearchKey('subjects', 'page'), 'subjectsPage')
    assert.equal(prefixSearchKey('d', 'pageSize'), 'dPageSize')
    assert.equal(prefixSearchKey(undefined, 'page'), 'page')

    const subjects = resolveServerTableKeys({
      paramPrefix: 'subjects',
      searchKey: 'keyword',
      filters: [{ columnId: 'status', searchKey: 'state', multiple: true }],
      dateRange: { startKey: 'from', endKey: 'to' },
      urlSorting: true,
      extraKeys: ['group'],
    })
    assert.deepEqual(subjects, {
      pageKey: 'subjectsPage',
      pageSizeKey: 'subjectsPageSize',
      keywordKey: 'subjectsKeyword',
      startKey: 'subjectsFrom',
      endKey: 'subjectsTo',
      sortKey: 'subjectsSort',
      orderKey: 'subjectsOrder',
      filters: [
        { columnId: 'status', searchKey: 'subjectsState', multiple: true },
      ],
      extra: [{ name: 'group', searchKey: 'subjectsGroup' }],
    })

    const incidents = resolveServerTableKeys({ paramPrefix: 'incidents' })
    assert.notEqual(subjects.pageKey, incidents.pageKey)
    assert.notEqual(subjects.pageSizeKey, incidents.pageSizeKey)
  })

  it('leaves optional features off unless they are configured', () => {
    assert.deepEqual(resolveServerTableKeys(), {
      pageKey: 'page',
      pageSizeKey: 'pageSize',
      keywordKey: null,
      startKey: null,
      endKey: null,
      sortKey: null,
      orderKey: null,
      filters: [],
      extra: [],
    })
  })
})

describe('server table filter values', () => {
  it('reads a single URL string as a one-item selection', () => {
    assert.deepEqual(readFilterValues('pending', false), ['pending'])
    assert.deepEqual(readFilterValues(undefined, false), [])
    assert.deepEqual(readFilterValues('', false), [])
    assert.deepEqual(readFilterValues(['a', 'b'], false), ['a'])
  })

  it('reads arrays for multi-select filters and drops invalid items', () => {
    assert.deepEqual(readFilterValues(['a', '', 2, null, { x: 1 }], true), [
      'a',
      '2',
    ])
    assert.deepEqual(readFilterValues('solo', true), ['solo'])
  })

  it('writes a string for single-select and an array for multi-select', () => {
    assert.equal(writeFilterValues(['pending'], false), 'pending')
    assert.deepEqual(writeFilterValues(['a', 'b'], true), ['a', 'b'])
    assert.equal(writeFilterValues([], false), undefined)
    assert.equal(writeFilterValues(undefined, true), undefined)
  })

  it('round-trips through the URL', () => {
    assert.deepEqual(
      readFilterValues(writeFilterValues(['failed'], false), false),
      ['failed']
    )
    assert.deepEqual(
      readFilterValues(writeFilterValues(['a', 'b'], true), true),
      ['a', 'b']
    )
  })
})

describe('server table date range', () => {
  const keys = resolveServerTableKeys({ dateRange: true })

  it('reads positive unix seconds and ignores anything else', () => {
    assert.deepEqual(
      readServerTableDateRange({ startTime: 1700000000, endTime: '5' }, keys),
      { start: 1700000000, end: undefined }
    )
    assert.deepEqual(
      readServerTableDateRange({ startTime: -1, endTime: 0 }, keys),
      { start: undefined, end: undefined }
    )
  })

  it('writes dates as unix seconds and clears missing ends', () => {
    assert.deepEqual(
      getDateRangeSearchPatch(
        { start: new Date(1700000000999), end: undefined },
        keys
      ),
      { startTime: 1700000000, endTime: undefined }
    )
    assert.deepEqual(
      getDateRangeSearchPatch({ start: new Date(Number.NaN) }, keys),
      { startTime: undefined, endTime: undefined }
    )
  })

  it('is a no-op when the table has no date range filter', () => {
    const plain = resolveServerTableKeys()
    assert.deepEqual(readServerTableDateRange({ startTime: 5 }, plain), {})
    assert.deepEqual(getDateRangeSearchPatch({ start: new Date() }, plain), {})
  })
})

describe('server table sorting', () => {
  const keys = resolveServerTableKeys({ urlSorting: true })

  it('reads sort column and direction, defaulting to descending', () => {
    assert.deepEqual(
      readServerTableSorting({ sort: 'id', order: 'asc' }, keys),
      [{ id: 'id', desc: false }]
    )
    assert.deepEqual(readServerTableSorting({ sort: 'id' }, keys), [
      { id: 'id', desc: true },
    ])
    assert.deepEqual(readServerTableSorting({}, keys), [])
  })

  it('writes and clears the sort keys', () => {
    assert.deepEqual(getSortingSearchPatch([{ id: 'id', desc: true }], keys), {
      sort: 'id',
      order: 'desc',
    })
    assert.deepEqual(getSortingSearchPatch([], keys), {
      sort: undefined,
      order: undefined,
    })
  })

  it('ignores URL sorting when it is not enabled', () => {
    const plain = resolveServerTableKeys()
    assert.deepEqual(readServerTableSorting({ sort: 'id' }, plain), [])
    assert.deepEqual(
      getSortingSearchPatch([{ id: 'id', desc: true }], plain),
      {}
    )
  })
})

describe('server table extra URL params', () => {
  const keys = resolveServerTableKeys({
    paramPrefix: 'subjects',
    dateRange: true,
    extraKeys: ['group', 'owner'],
  })

  it('reads set values under their unprefixed names', () => {
    assert.deepEqual(
      readServerTableExtra({ subjectsGroup: 'vip', subjectsOwner: '' }, keys),
      { group: 'vip' }
    )
  })

  it('maps patches to prefixed keys and ignores undeclared names', () => {
    assert.deepEqual(
      getExtraSearchPatch({ group: 'vip', owner: '', other: 1 }, keys),
      { subjectsGroup: 'vip', subjectsOwner: undefined }
    )
  })

  it('detects and resets filters that live outside column filters', () => {
    assert.equal(hasAdditionalFilters({}, keys), false)
    assert.equal(hasAdditionalFilters({ subjectsGroup: 'vip' }, keys), true)
    assert.equal(hasAdditionalFilters({ subjectsStartTime: 10 }, keys), true)
    // 别的表的参数不算这张表的筛选
    assert.equal(
      hasAdditionalFilters({ group: 'vip', startTime: 10 }, keys),
      false
    )

    assert.deepEqual(getAdditionalFiltersResetPatch(keys), {
      subjectsPage: undefined,
      subjectsStartTime: undefined,
      subjectsEndTime: undefined,
      subjectsGroup: undefined,
      subjectsOwner: undefined,
    })
  })
})

describe('server table query params', () => {
  it('converts table state into one-based request params', () => {
    const params = buildServerTableParams({
      pagination: { pageIndex: 2, pageSize: 50 },
      keyword: '  order-1  ',
      columnFilters: [
        { id: 'status', value: ['pending'] },
        { id: 'empty', value: [] },
      ],
      dateRange: { start: 100, end: 200 },
      sorting: [{ id: 'created_time', desc: true }],
      extra: { group: 'vip' },
    })

    assert.deepEqual(params, {
      page: 3,
      pageSize: 50,
      keyword: 'order-1',
      filters: { status: ['pending'] },
      startTime: 100,
      endTime: 200,
      sortBy: 'created_time',
      sortOrder: 'desc',
      extra: { group: 'vip' },
    })
    assert.equal(getSingleFilter(params, 'status'), 'pending')
    assert.equal(getSingleFilter(params, 'missing'), undefined)
  })

  it('falls back to empty values when nothing is filtered', () => {
    assert.deepEqual(
      buildServerTableParams({ pagination: { pageIndex: 0, pageSize: 20 } }),
      {
        page: 1,
        pageSize: 20,
        keyword: '',
        filters: {},
        startTime: undefined,
        endTime: undefined,
        sortBy: undefined,
        sortOrder: undefined,
        extra: {},
      }
    )
  })

  it('keeps the selection scope across pages but not across filters', () => {
    const base = buildServerTableParams({
      pagination: { pageIndex: 0, pageSize: 20 },
      columnFilters: [{ id: 'status', value: ['pending'] }],
    })
    const nextPage = { ...base, page: 2 }
    const otherFilter = { ...base, filters: { status: ['success'] } }
    const otherPageSize = { ...base, pageSize: 50 }

    assert.equal(
      getServerTableSelectionScope(base),
      getServerTableSelectionScope(nextPage)
    )
    assert.notEqual(
      getServerTableSelectionScope(base),
      getServerTableSelectionScope(otherFilter)
    )
    assert.notEqual(
      getServerTableSelectionScope(base),
      getServerTableSelectionScope(otherPageSize)
    )
  })
})
