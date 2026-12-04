import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import {
  defaultTicketScopeView,
  isTicketAdminRole,
  resolveTicketScopeView,
  ticketScopeParamForView,
  ticketScopeRequestParam,
  ticketScopeViewsForRole,
  toTicketScopeParam,
} from './ticket-scope'

const SUPPORT = 5
const FINANCE = 7
const ADMIN = 10
const ROOT = 100

describe('ticket scope views', () => {
  it('treats only admin and above as ticket admins', () => {
    assert.equal(isTicketAdminRole(undefined), false)
    assert.equal(isTicketAdminRole(1), false)
    assert.equal(isTicketAdminRole(SUPPORT), false)
    assert.equal(isTicketAdminRole(FINANCE), false)
    assert.equal(isTicketAdminRole(ADMIN), true)
    assert.equal(isTicketAdminRole(ROOT), true)
  })

  it('offers "all" to admins only', () => {
    assert.deepEqual(ticketScopeViewsForRole(ADMIN), [
      'all',
      'mine',
      'unassigned',
    ])
    assert.deepEqual(ticketScopeViewsForRole(ROOT), [
      'all',
      'mine',
      'unassigned',
    ])
    assert.deepEqual(ticketScopeViewsForRole(SUPPORT), ['mine', 'unassigned'])
    assert.deepEqual(ticketScopeViewsForRole(FINANCE), ['mine', 'unassigned'])
  })

  it('only accepts scope values the backend knows', () => {
    assert.equal(toTicketScopeParam('mine'), 'mine')
    assert.equal(toTicketScopeParam('unassigned'), 'unassigned')
    assert.equal(toTicketScopeParam('all'), undefined)
    assert.equal(toTicketScopeParam('MINE'), undefined)
    assert.equal(toTicketScopeParam(undefined), undefined)
    assert.equal(toTicketScopeParam(1), undefined)
  })

  it('defaults admins to all tickets and support / finance to unclaimed', () => {
    assert.equal(defaultTicketScopeView(ADMIN), 'all')
    assert.equal(defaultTicketScopeView(ROOT), 'all')
    assert.equal(defaultTicketScopeView(SUPPORT), 'unassigned')
    assert.equal(defaultTicketScopeView(FINANCE), 'unassigned')
  })

  it('falls back to the role default when the URL has no usable scope', () => {
    assert.equal(resolveTicketScopeView(undefined, ADMIN), 'all')
    assert.equal(resolveTicketScopeView('bogus', ADMIN), 'all')
    assert.equal(resolveTicketScopeView(undefined, SUPPORT), 'unassigned')
    assert.equal(resolveTicketScopeView('all', FINANCE), 'unassigned')
  })

  it('reads an explicit scope from the URL for every staff role', () => {
    for (const role of [SUPPORT, FINANCE, ADMIN, ROOT]) {
      assert.equal(resolveTicketScopeView('mine', role), 'mine')
      assert.equal(resolveTicketScopeView('unassigned', role), 'unassigned')
    }
  })

  it('keeps the role default out of the URL', () => {
    assert.equal(ticketScopeParamForView('all', ADMIN), undefined)
    assert.equal(ticketScopeParamForView('unassigned', SUPPORT), undefined)
    assert.equal(ticketScopeParamForView('unassigned', FINANCE), undefined)
  })

  it('writes every non-default view into the URL', () => {
    assert.equal(ticketScopeParamForView('mine', ADMIN), 'mine')
    assert.equal(ticketScopeParamForView('unassigned', ADMIN), 'unassigned')
    assert.equal(ticketScopeParamForView('mine', SUPPORT), 'mine')
    assert.equal(ticketScopeParamForView('mine', FINANCE), 'mine')
  })

  it('always tells the backend the scope except for all tickets', () => {
    // 后端不带 scope 时给客服 / 财务的是「指派给我的」，所以默认的待认领也必须写明
    assert.equal(ticketScopeRequestParam('all'), undefined)
    assert.equal(ticketScopeRequestParam('mine'), 'mine')
    assert.equal(ticketScopeRequestParam('unassigned'), 'unassigned')
  })

  it('never asks the backend for a view the role does not have', () => {
    assert.equal(ticketScopeParamForView('all', SUPPORT), undefined)
    assert.equal(ticketScopeParamForView('all', FINANCE), undefined)
  })

  it('round-trips each offered view through the URL', () => {
    for (const role of [SUPPORT, FINANCE, ADMIN, ROOT]) {
      for (const view of ticketScopeViewsForRole(role)) {
        assert.equal(
          resolveTicketScopeView(ticketScopeParamForView(view, role), role),
          view
        )
      }
    }
  })
})
