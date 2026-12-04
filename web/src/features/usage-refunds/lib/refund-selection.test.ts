import assert from 'node:assert/strict'
import { describe, test } from 'node:test'
import {
  canExecuteRefund,
  defaultItemFilter,
  eligibleCandidates,
  filterRefundItems,
  initialRefundScreen,
  isAllPicked,
  isPreviewDisabled,
  pickedAnomalyQuota,
  preselectPicks,
  refundScreenReducer,
  selectAllPicks,
  setPickAmount,
  showsPreviewControls,
  sortedLogIDs,
  toggleLogID,
  togglePick,
} from './refund-selection'
import type {
  BillingAnomalyItem,
  RefundCandidate,
  RefundItem,
  RefundView,
} from './refunds'

const candidate = (log_id: number, status = 'eligible') =>
  ({ log_id, quota: 100, status }) as RefundCandidate
const items = [candidate(1), candidate(2, 'already_refunded'), candidate(3)]
const eligible = eligibleCandidates(items)

describe('manual return picks', () => {
  test('only eligible logs can be picked in bulk', () => {
    assert.deepEqual(
      eligible.map((item) => item.log_id),
      [1, 3]
    )
    assert.deepEqual(selectAllPicks({}, eligible, true), { 1: '', 3: '' })
    assert.deepEqual(selectAllPicks({ 1: '0.5', 3: '' }, eligible, false), {})
  })
  test('select all keeps amounts that were already typed', () => {
    assert.deepEqual(selectAllPicks({ 3: '0.25' }, eligible, true), {
      1: '',
      3: '0.25',
    })
  })
  test('toggling keeps a typed amount and unpicking removes the entry', () => {
    const picks = { 1: '0.5' }
    assert.deepEqual(togglePick(picks, 1, true), { 1: '0.5' })
    assert.deepEqual(togglePick(picks, 3, true), { 1: '0.5', 3: '' })
    assert.deepEqual(togglePick(picks, 1, false), {})
    assert.deepEqual(picks, { 1: '0.5' })
    assert.deepEqual(setPickAmount(picks, 1, '0.1'), { 1: '0.1' })
  })
  test('pasted request IDs preselect the eligible logs, a plain load selects nothing', () => {
    assert.deepEqual(preselectPicks(items, ['req-a']), { 1: '', 3: '' })
    assert.deepEqual(preselectPicks(items, []), {})
  })
  test('the select-all box is checked only when every eligible log is picked', () => {
    assert.equal(isAllPicked({ 1: '', 3: '' }, eligible), true)
    assert.equal(isAllPicked({ 1: '' }, eligible), false)
    assert.equal(isAllPicked({}, []), false)
  })
})

describe('billing anomaly picks', () => {
  test('log IDs are handed over in ascending order', () => {
    const picked = toggleLogID(toggleLogID(new Set([30]), 4, true), 12, true)
    assert.deepEqual(sortedLogIDs(picked), [4, 12, 30])
    assert.deepEqual(sortedLogIDs(toggleLogID(picked, 12, false)), [4, 30])
  })
  test('the picked amount only counts picked refundable logs', () => {
    const refundable = [
      { log_id: 1, quota: 100 },
      { log_id: 2, quota: 50 },
    ] as BillingAnomalyItem[]
    assert.equal(pickedAnomalyQuota(refundable, new Set([2, 99])), 50)
    assert.equal(pickedAnomalyQuota(refundable, new Set()), 0)
  })
})

describe('preview result filter', () => {
  const rows = [
    { log_id: 1, status: 'eligible' },
    { log_id: 2, status: 'already_refunded' },
    { log_id: 0, status: 'missing' },
  ] as RefundItem[]
  const ids = (itemFilter: string) =>
    filterRefundItems(rows, itemFilter).map((item) => item.log_id)
  test('eligible, skipped and all partition the batch', () => {
    assert.deepEqual(ids('eligible'), [1])
    assert.deepEqual(ids('skipped'), [2, 0])
    assert.deepEqual(ids('all'), [1, 2, 0])
  })
  test('a batch with nothing eligible opens on the skipped reasons', () => {
    assert.equal(defaultItemFilter({ count: 3 }), 'eligible')
    assert.equal(defaultItemFilter({ count: 0 }), 'skipped')
  })
})

describe('action guards', () => {
  test('execute is offered only for a preview batch with eligible records', () => {
    assert.equal(canExecuteRefund({ status: 'preview', count: 2 }), true)
    assert.equal(canExecuteRefund({ status: 'preview', count: 0 }), false)
    assert.equal(canExecuteRefund({ status: 'executed', count: 2 }), false)
    assert.equal(canExecuteRefund(null), false)
  })
  test('preview needs a reason, and in manual mode at least one pick', () => {
    const base = { busy: false, reason: 'r', mode: 'filters', pickedCount: 0 }
    const disabled = (patch: object) =>
      isPreviewDisabled({ ...base, ...patch } as Parameters<
        typeof isPreviewDisabled
      >[0])
    assert.equal(disabled({}), false)
    assert.equal(disabled({ busy: true }), true)
    assert.equal(disabled({ reason: '   ' }), true)
    assert.equal(disabled({ mode: 'manual' }), true)
    assert.equal(disabled({ mode: 'manual', pickedCount: 1 }), false)
    assert.equal(disabled({ mode: 'anomalies' }), false)
  })
  test('anomaly mode shows the reason and preview only after records are handed over', () => {
    assert.equal(showsPreviewControls('filters', 0), true)
    assert.equal(showsPreviewControls('manual', 0), true)
    assert.equal(showsPreviewControls('anomalies', 0), false)
    assert.equal(showsPreviewControls('anomalies', 2), true)
  })
})

describe('result screen state', () => {
  const view = (patch: Partial<RefundView>) =>
    ({ id: 'b', status: 'preview', count: 2, ...patch }) as RefundView
  const show = (state = initialRefundScreen, patch: Partial<RefundView> = {}) =>
    refundScreenReducer(state, { type: 'show-view', view: view(patch) })

  test('showing a batch always withdraws the confirmation', () => {
    const confirmed = refundScreenReducer(show(), {
      type: 'set-confirmed',
      confirmed: true,
    })
    assert.equal(confirmed.confirmed, true)
    // Refresh, execute result or reopening: same batch, must confirm again.
    const again = show(confirmed)
    assert.equal(again.confirmed, false)
    assert.equal(again.viewSeq, confirmed.viewSeq + 1)
  })
  test('showing a batch resets the item filter and closes the history list', () => {
    const history = refundScreenReducer(initialRefundScreen, {
      type: 'show-history',
    })
    assert.equal(history.historyOpen, true)
    const filtered = refundScreenReducer(show(history), {
      type: 'set-item-filter',
      itemFilter: 'all',
    })
    assert.equal(filtered.historyOpen, false)
    assert.equal(filtered.itemFilter, 'all')
    assert.equal(show(filtered).itemFilter, 'eligible')
    assert.equal(show(filtered, { count: 0 }).itemFilter, 'skipped')
  })
  test('history and back both drop the current batch', () => {
    const shown = show()
    const history = refundScreenReducer(shown, { type: 'show-history' })
    assert.equal(history.view, null)
    assert.equal(history.historyOpen, true)
    const back = refundScreenReducer(history, { type: 'back' })
    assert.equal(back.view, null)
    assert.equal(back.historyOpen, false)
    assert.equal(refundScreenReducer(shown, { type: 'back' }).view, null)
  })
})
