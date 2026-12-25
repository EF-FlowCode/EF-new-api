import assert from 'node:assert/strict'
import { test } from 'node:test'
import { formatUptimePct } from './format'

test('empty denominators and old servers differ from measured zero', () => {
  assert.equal(formatUptimePct(null), '—')
  assert.equal(formatUptimePct(undefined), '—')
  assert.equal(formatUptimePct(0), '0.00%')
  assert.equal(formatUptimePct(98.3456), '98.35%')
})
