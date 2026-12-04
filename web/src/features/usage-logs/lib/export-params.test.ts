import assert from 'node:assert/strict'
import { describe, test } from 'node:test'
import { buildLogExportParams } from './export-params'

const start = new Date(1_795_536_000_000)
const end = new Date(1_795_622_399_000)

describe('usage log export parameters', () => {
  test('keeps bar filters, uses the dialog group and drops pagination', () => {
    const params = buildLogExportParams(
      { model: 'gpt-4o', token: 'key', group: 'bar-group', channel: '81' },
      '2',
      { start, end, group: 'dialog-group', userId: null, channel: null },
      false
    )
    assert.equal(params.model_name, 'gpt-4o')
    assert.equal(params.token_name, 'key')
    assert.equal(params.type, 2)
    assert.equal(params.group, 'dialog-group')
    assert.equal(params.start_timestamp, 1_795_536_000)
    assert.equal(params.end_timestamp, 1_795_622_399)
    assert.ok(!('p' in params))
    assert.ok(!('page_size' in params))
    assert.ok(!('channel' in params))
  })

  test('an empty dialog group exports every group', () => {
    const params = buildLogExportParams(
      { group: 'bar-group' },
      '',
      { start, end, group: '', userId: null, channel: null },
      false
    )
    assert.ok(!('group' in params))
  })

  test('only a super admin sends user and channel', () => {
    const selection = { start, end, group: '', userId: 7, channel: 81 }
    const admin = buildLogExportParams({}, '', selection, true)
    assert.equal(admin.user_id, 7)
    assert.equal(admin.channel, 81)

    const self = buildLogExportParams({}, '', selection, false)
    assert.ok(!('user_id' in self))
    assert.ok(!('channel' in self))
  })

  test('a super admin without user or channel exports everything', () => {
    const params = buildLogExportParams(
      { userId: '5', channel: '81' },
      '',
      { start, end, group: '', userId: null, channel: null },
      true
    )
    assert.ok(!('user_id' in params))
    assert.ok(!('channel' in params))
  })
})
