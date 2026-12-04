import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import type { TicketStaffUser } from '../types'
import {
  getAssigneeName,
  getStaffDisplayName,
  getTicketAssigneeId,
  getTicketAssignPermissions,
  hasTicketAssignAction,
  indexTicketStaff,
} from './ticket-assignment'

const SUPPORT = 5
const FINANCE = 7
const ADMIN = 10
const ROOT = 100

const STAFF: TicketStaffUser[] = [
  { id: 1, username: 'root', display_name: 'Root', role: ROOT },
  { id: 21, username: 'cs_alice', display_name: '  ', role: SUPPORT },
  { id: 22, username: 'cs_bob', display_name: 'Bob', role: SUPPORT },
]

describe('ticket assignee display', () => {
  it('treats a missing, zero or dirty assignee as unassigned', () => {
    assert.equal(getTicketAssigneeId({}), 0)
    assert.equal(getTicketAssigneeId({ assignee_id: 0 }), 0)
    assert.equal(getTicketAssigneeId({ assignee_id: -1 }), 0)
    assert.equal(getTicketAssigneeId({ assignee_id: 1.5 }), 0)
    assert.equal(getTicketAssigneeId({ assignee_id: 22 }), 22)
  })

  it('prefers the display name and falls back to username, then ID', () => {
    assert.equal(getStaffDisplayName(STAFF[0]), 'Root')
    assert.equal(getStaffDisplayName(STAFF[1]), 'cs_alice')
    assert.equal(getStaffDisplayName({ id: 9, username: '' }), '#9')
  })

  it('resolves names from the staff list without per-row requests', () => {
    const staffById = indexTicketStaff(STAFF)
    assert.equal(getAssigneeName(22, staffById), 'Bob')
    assert.equal(getAssigneeName(21, staffById), 'cs_alice')
  })

  it('shows nothing for unassigned and the ID for staff no longer listed', () => {
    const staffById = indexTicketStaff(STAFF)
    assert.equal(getAssigneeName(0, staffById), null)
    assert.equal(getAssigneeName(77, staffById), '#77')
    assert.equal(getAssigneeName(22, new Map()), '#22')
  })
})

describe('ticket assign permissions', () => {
  it('lets admins and above assign anyone and unassign', () => {
    for (const role of [ADMIN, ROOT]) {
      assert.deepEqual(
        getTicketAssignPermissions({ role, currentUserId: 1, assigneeId: 22 }),
        { canClaim: false, canAssign: true, canUnassign: true }
      )
    }
  })

  it('offers admins claim but not unassign on an unassigned ticket', () => {
    assert.deepEqual(
      getTicketAssignPermissions({
        role: ADMIN,
        currentUserId: 1,
        assigneeId: 0,
      }),
      { canClaim: true, canAssign: true, canUnassign: false }
    )
  })

  it('lets support and finance claim unassigned tickets only', () => {
    for (const role of [SUPPORT, FINANCE]) {
      assert.deepEqual(
        getTicketAssignPermissions({ role, currentUserId: 21, assigneeId: 0 }),
        { canClaim: true, canAssign: false, canUnassign: false }
      )
    }
  })

  it('gives support and finance nothing to do on an assigned ticket', () => {
    for (const role of [SUPPORT, FINANCE]) {
      for (const assigneeId of [21, 22]) {
        const permissions = getTicketAssignPermissions({
          role,
          currentUserId: 21,
          assigneeId,
        })
        assert.equal(hasTicketAssignAction(permissions), false)
      }
    }
  })

  it('offers nothing without a signed-in user', () => {
    for (const currentUserId of [undefined, 0]) {
      const permissions = getTicketAssignPermissions({
        role: ADMIN,
        currentUserId,
        assigneeId: 0,
      })
      assert.equal(hasTicketAssignAction(permissions), false)
    }
  })
})
