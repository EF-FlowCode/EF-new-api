import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import {
  adminTicketListSearchSchema,
  DEFAULT_TICKET_LIST_PREFS,
  getTicketListRestorePatch,
  hasTicketListSearchParams,
  parseTicketListPrefs,
  sanitizeTicketListPrefs,
  ticketListPrefsFromSearch,
  ticketListPrefsKey,
  ticketListPrefsToSearch,
  ticketListSearchSchema,
  ticketStatusFromToken,
  ticketStatusToToken,
  toTicketSortField,
  type TicketListPrefs,
} from './ticket-list-view'

const INVOICE_VIEW: TicketListPrefs = {
  pageSize: 50,
  statusFilter: 2,
  typeFilter: 'invoice',
  sortField: 'priority',
  sortDir: 'asc',
  scope: null,
}

describe('ticket list view memory', () => {
  it('keeps the pre-migration storage keys, one per side', () => {
    assert.equal(
      ticketListPrefsKey(false),
      'eflow:ticket-list-prefs:v1:/tickets'
    )
    assert.equal(
      ticketListPrefsKey(true),
      'eflow:ticket-list-prefs:v1:/admin-tickets'
    )
  })

  it('maps status tokens to backend numbers and back', () => {
    assert.equal(ticketStatusFromToken('pending'), 1)
    assert.equal(ticketStatusFromToken('in_progress'), 2)
    assert.equal(ticketStatusFromToken('resolved'), 3)
    assert.equal(ticketStatusFromToken('closed'), 4)
    assert.equal(ticketStatusFromToken('toString'), undefined)
    assert.equal(ticketStatusFromToken(1), undefined)
    assert.equal(ticketStatusToToken(4), 'closed')
    assert.equal(ticketStatusToToken('all'), undefined)
    assert.equal(ticketStatusToToken(9), undefined)
  })

  it('only accepts whitelisted sort fields', () => {
    assert.equal(toTicketSortField('updated_time'), 'updated_time')
    assert.equal(toTicketSortField('subject'), undefined)
    assert.equal(toTicketSortField(undefined), undefined)
  })

  it('reads prefs stored by the old page unchanged', () => {
    const stored = JSON.stringify({
      pageSize: 50,
      statusFilter: 2,
      typeFilter: 'invoice',
      sortField: 'priority',
      sortDir: 'asc',
    })
    assert.deepEqual(parseTicketListPrefs(stored), INVOICE_VIEW)
  })

  it('falls back field by field on dirty stored data', () => {
    assert.deepEqual(
      sanitizeTicketListPrefs({
        pageSize: 37,
        statusFilter: 9,
        typeFilter: 'bogus',
        sortField: 'subject',
        sortDir: 'sideways',
        scope: 'everyone',
      }),
      DEFAULT_TICKET_LIST_PREFS
    )
    assert.deepEqual(
      sanitizeTicketListPrefs({ pageSize: 20, statusFilter: 'nope' }),
      { ...DEFAULT_TICKET_LIST_PREFS, pageSize: 20 }
    )
    assert.deepEqual(sanitizeTicketListPrefs(null), DEFAULT_TICKET_LIST_PREFS)
  })

  it('treats missing or corrupt storage as nothing remembered', () => {
    assert.equal(parseTicketListPrefs(null), null)
    assert.equal(parseTicketListPrefs(''), null)
    assert.equal(parseTicketListPrefs('{not json'), null)
    assert.equal(parseTicketListPrefs('"text"'), null)
    assert.equal(parseTicketListPrefs('null'), null)
  })

  it('round-trips a view through URL params', () => {
    const search = ticketListPrefsToSearch(INVOICE_VIEW)
    assert.deepEqual(search, {
      pageSize: 50,
      status: 'in_progress',
      type: 'invoice',
      sort: 'priority',
      order: 'asc',
      scope: undefined,
    })
    assert.deepEqual(ticketListPrefsFromSearch(search), INVOICE_VIEW)
  })

  it('remembers the admin scope view and puts it back into the URL', () => {
    const unclaimed: TicketListPrefs = {
      ...DEFAULT_TICKET_LIST_PREFS,
      scope: 'unassigned',
    }
    assert.deepEqual(
      ticketListPrefsFromSearch({ scope: 'unassigned' }),
      unclaimed
    )
    assert.equal(ticketListPrefsToSearch(unclaimed).scope, 'unassigned')
    assert.deepEqual(parseTicketListPrefs(JSON.stringify({ scope: 'mine' })), {
      ...DEFAULT_TICKET_LIST_PREFS,
      scope: 'mine',
    })
    // 只记了范围也算非默认视图，进入页面时要恢复
    assert.deepEqual(getTicketListRestorePatch({}, unclaimed), {
      ...ticketListPrefsToSearch(DEFAULT_TICKET_LIST_PREFS),
      scope: 'unassigned',
    })
    // URL 里已经带了范围就以 URL 为准
    assert.equal(getTicketListRestorePatch({ scope: 'mine' }, unclaimed), null)
  })

  it('ignores a scope the backend does not know', () => {
    assert.equal(ticketListPrefsFromSearch({ scope: 'all' }).scope, null)
    assert.equal(sanitizeTicketListPrefs({ scope: 7 }).scope, null)
  })

  it('keeps defaults out of the URL', () => {
    assert.deepEqual(ticketListPrefsToSearch(DEFAULT_TICKET_LIST_PREFS), {
      pageSize: undefined,
      status: undefined,
      type: undefined,
      sort: undefined,
      order: undefined,
      scope: undefined,
    })
    // 没有排序列时，残留的排序方向不进 URL
    assert.equal(
      ticketListPrefsToSearch({ ...DEFAULT_TICKET_LIST_PREFS, sortDir: 'asc' })
        .order,
      undefined
    )
  })

  it('does not remember the page number or either search box', () => {
    assert.deepEqual(
      ticketListPrefsFromSearch({
        page: 7,
        companyName: 'ACME',
        keyword: 'refund',
      }),
      DEFAULT_TICKET_LIST_PREFS
    )
  })

  it('reads the sort direction the same way the table kit does', () => {
    assert.equal(
      ticketListPrefsFromSearch({ sort: 'id', order: 'asc' }).sortDir,
      'asc'
    )
    assert.equal(ticketListPrefsFromSearch({ sort: 'id' }).sortDir, 'desc')
    assert.deepEqual(
      ticketListPrefsFromSearch({ order: 'asc' }),
      DEFAULT_TICKET_LIST_PREFS
    )
  })

  it('detects any list param in the URL', () => {
    assert.equal(hasTicketListSearchParams({}), false)
    assert.equal(hasTicketListSearchParams({ type: undefined }), false)
    assert.equal(hasTicketListSearchParams({ companyName: '' }), false)
    assert.equal(hasTicketListSearchParams({ unrelated: 'x' }), false)
    assert.equal(hasTicketListSearchParams({ page: 2 }), true)
    assert.equal(hasTicketListSearchParams({ companyName: 'ACME' }), true)
    assert.equal(hasTicketListSearchParams({ order: 'asc' }), true)
    assert.equal(hasTicketListSearchParams({ scope: 'unassigned' }), true)
    assert.equal(hasTicketListSearchParams({ keyword: 'refund' }), true)
    assert.equal(hasTicketListSearchParams({ keyword: '' }), false)
  })

  it('restores the last view only when the URL has no list params', () => {
    assert.deepEqual(
      getTicketListRestorePatch({}, INVOICE_VIEW),
      ticketListPrefsToSearch(INVOICE_VIEW)
    )
    // URL 为准：哪怕只有页码，也不覆盖
    assert.equal(getTicketListRestorePatch({ page: 2 }, INVOICE_VIEW), null)
    assert.equal(
      getTicketListRestorePatch({ status: 'closed' }, INVOICE_VIEW),
      null
    )
  })

  it('has nothing to restore without a remembered non-default view', () => {
    assert.equal(getTicketListRestorePatch({}, null), null)
    assert.equal(getTicketListRestorePatch({}, DEFAULT_TICKET_LIST_PREFS), null)
  })
})

describe('ticket list search schema', () => {
  it('accepts a full valid URL', () => {
    const search = {
      page: 2,
      pageSize: 50,
      status: 'resolved',
      type: 'refund',
      sort: 'created_time',
      order: 'asc',
    }
    assert.deepEqual(ticketListSearchSchema.parse(search), search)
  })

  it('drops invalid values instead of failing the route', () => {
    const parsed = ticketListSearchSchema.parse({
      pageSize: 'many',
      status: 1,
      type: 'bogus',
      sort: 'subject',
      order: 'up',
    })
    assert.equal(parsed.pageSize, 10)
    assert.equal(parsed.status, undefined)
    assert.equal(parsed.type, undefined)
    assert.equal(parsed.sort, undefined)
    assert.equal(parsed.order, undefined)
  })

  it('only the admin list knows the company search param', () => {
    assert.equal(
      'companyName' in ticketListSearchSchema.parse({ companyName: 'ACME' }),
      false
    )
    assert.equal(
      adminTicketListSearchSchema.parse({ companyName: 'ACME' }).companyName,
      'ACME'
    )
    assert.equal(
      adminTicketListSearchSchema.parse({ companyName: 'x'.repeat(256) })
        .companyName,
      undefined
    )
  })

  it('only the admin list knows the keyword param', () => {
    assert.equal(
      'keyword' in ticketListSearchSchema.parse({ keyword: 'refund' }),
      false
    )
    assert.equal(
      adminTicketListSearchSchema.parse({ keyword: 'refund' }).keyword,
      'refund'
    )
    assert.equal(adminTicketListSearchSchema.parse({}).keyword, undefined)
  })

  it('reads a hand-typed numeric keyword as a ticket ID search', () => {
    // 路由把 ?keyword=123 解析成数字；按工单号搜索不能因此被丢掉
    assert.equal(
      adminTicketListSearchSchema.parse({ keyword: 123 }).keyword,
      '123'
    )
    assert.equal(
      adminTicketListSearchSchema.parse({ keyword: ['a'] }).keyword,
      undefined
    )
    assert.equal(
      adminTicketListSearchSchema.parse({ keyword: true }).keyword,
      undefined
    )
  })

  it('only the admin list knows the scope param', () => {
    assert.equal(
      'scope' in ticketListSearchSchema.parse({ scope: 'unassigned' }),
      false
    )
    assert.equal(
      adminTicketListSearchSchema.parse({ scope: 'unassigned' }).scope,
      'unassigned'
    )
    assert.equal(
      adminTicketListSearchSchema.parse({ scope: 'mine' }).scope,
      'mine'
    )
    assert.equal(
      adminTicketListSearchSchema.parse({ scope: 'all' }).scope,
      undefined
    )
  })
})
