import { AxiosError, type AxiosResponse } from 'axios'
import assert from 'node:assert/strict'
import { describe, test } from 'node:test'
import {
  ANOMALY_LOW_OUTPUT,
  buildAnomalyQuery,
  buildCandidateQuery,
  buildPreviewSelection,
  buildRefundFilter,
  executeRefundWithRecovery,
  refundErrorMessage,
  refundRangeTimestamps,
  type RefundFilterConditions,
  type RefundPreviewInput,
  type RefundRange,
} from './refund-requests'
import type { RefundCandidate, RefundView } from './refunds'

// What actually goes over the wire: undefined fields are dropped by JSON.
const wire = (value: unknown) => JSON.parse(JSON.stringify(value))

const START = 1_700_000_000
const range = {
  start: new Date(START * 1000),
  // 日期选择器的「今天」等快捷范围以 .999 毫秒结尾。
  end: new Date((START + 86399) * 1000 + 999),
}
const emptyFilter = {
  group: '',
  channel: '',
  username: '',
  user_id: '',
  model_name: '',
  token_name: '',
  request_id: '',
  upstream_request_id: '',
}
const conditions = (
  patch: Partial<RefundFilterConditions> = {}
): RefundFilterConditions => ({
  range,
  filter: emptyFilter,
  lowOutput: true,
  maxOutput: '1',
  excludeGroups: '',
  ...patch,
})
const previewInput = (
  patch: Partial<RefundPreviewInput> = {}
): RefundPreviewInput => ({
  mode: 'filters',
  reason: ' outage ',
  includeGone: false,
  conditions: conditions(),
  candidates: [],
  picks: {},
  anomalyLogIDs: [],
  ...patch,
})

describe('refund time range', () => {
  test('timestamps are whole seconds even when the picker hands over milliseconds', () => {
    assert.deepEqual(refundRangeTimestamps(range), {
      startTimestamp: START,
      endTimestamp: START + 86399,
    })
  })
  test('missing, reversed or over-31-day ranges are rejected', () => {
    const start = new Date(START * 1000)
    const invalid = [
      {},
      { start },
      { end: start },
      { start, end: new Date((START - 1) * 1000) },
      { start, end: new Date((START + 31 * 86400 + 1) * 1000) },
      { start: new Date(0), end: start },
      { start: new Date(NaN), end: start },
    ]
    for (const value of invalid) {
      assert.throws(
        () => refundRangeTimestamps(value),
        /Invalid refund time range/
      )
    }
    assert.doesNotThrow(() =>
      refundRangeTimestamps({
        start,
        end: new Date((START + 31 * 86400) * 1000),
      })
    )
    assert.doesNotThrow(() => refundRangeTimestamps({ start, end: start }))
  })
})

describe('filter mode preview request', () => {
  test('empty filters send blank strings, zero IDs and the output limit', () => {
    const built = buildPreviewSelection(previewInput())
    assert.deepEqual(wire(built.selection), {
      reason: ' outage ',
      include_client_gone: false,
      filter: {
        start_timestamp: START,
        end_timestamp: START + 86399,
        group: '',
        channel: 0,
        username: '',
        user_id: 0,
        model_name: '',
        token_name: '',
        request_id: '',
        max_completion_tokens: 1,
        upstream_request_id: '',
      },
    })
    assert.equal(built.rememberExcludeGroups, '')
  })
  test('every filter field is passed through untrimmed, IDs as numbers', () => {
    const built = buildPreviewSelection(
      previewInput({
        includeGone: true,
        conditions: conditions({
          filter: {
            group: 'vip',
            channel: '168',
            username: ' alice ',
            user_id: '42',
            model_name: 'gpt',
            token_name: 'key',
            request_id: 'req-1',
            upstream_request_id: 'up-1',
          },
          lowOutput: false,
          maxOutput: 'ignored',
          excludeGroups: 'a, b；a  c',
        }),
      })
    )
    assert.deepEqual(wire(built.selection), {
      reason: ' outage ',
      include_client_gone: true,
      filter: {
        start_timestamp: START,
        end_timestamp: START + 86399,
        group: 'vip',
        channel: 168,
        username: ' alice ',
        user_id: 42,
        model_name: 'gpt',
        token_name: 'key',
        request_id: 'req-1',
        upstream_request_id: 'up-1',
        exclude_groups: ['a', 'b', 'c'],
      },
    })
    assert.equal(built.rememberExcludeGroups, 'a, b, c')
  })
  test('output limit zero is sent, not dropped', () => {
    const { filter } = buildRefundFilter(conditions({ maxOutput: '0' }))
    assert.equal(wire(filter).max_completion_tokens, 0)
  })
  test('invalid conditions fail before anything is built', () => {
    const invalid: [Partial<RefundFilterConditions>, RegExp][] = [
      [{ maxOutput: '' }, /Invalid output token limit/],
      [{ maxOutput: '-1' }, /Invalid output token limit/],
      [{ maxOutput: '1.5' }, /Invalid output token limit/],
      [{ range: {} }, /Invalid refund time range/],
      [{ filter: { ...emptyFilter, channel: '1.5' } }, /Invalid filter ID/],
      [{ filter: { ...emptyFilter, user_id: '-3' } }, /Invalid filter ID/],
      [{ filter: { ...emptyFilter, user_id: '1e3' } }, /Invalid filter ID/],
      [{ excludeGroups: 'x'.repeat(65) }, /Invalid excluded group list/],
    ]
    for (const [patch, message] of invalid) {
      assert.throws(() => buildRefundFilter(conditions(patch)), message)
    }
    // The output limit is checked first, as before.
    assert.throws(
      () => buildRefundFilter(conditions({ maxOutput: '', range: {} })),
      /Invalid output token limit/
    )
  })
})

describe('manual and anomaly preview requests', () => {
  const candidate = (log_id: number, quota: number, status = 'eligible') =>
    ({ log_id, quota, status }) as RefundCandidate
  test('manual mode sends picked log IDs and ignores the filter form', () => {
    const built = buildPreviewSelection(
      previewInput({
        mode: 'manual',
        includeGone: true,
        conditions: conditions({ range: {}, maxOutput: '' }),
        candidates: [candidate(9, 100), candidate(3, 100)],
        picks: { 9: '', 3: '' },
      })
    )
    assert.deepEqual(wire(built.selection), {
      reason: ' outage ',
      include_client_gone: true,
      log_ids: [3, 9],
    })
    assert.equal(built.rememberExcludeGroups, undefined)
  })
  test('manual mode without picks or with a stale pick is rejected', () => {
    assert.throws(
      () => buildPreviewSelection(previewInput({ mode: 'manual' })),
      /Select at least one record/
    )
    assert.throws(
      () =>
        buildPreviewSelection(
          previewInput({ mode: 'manual', candidates: [], picks: { 3: '' } })
        ),
      /Invalid refund amount/
    )
  })
  test('anomaly mode sends the handed-over log IDs as they are', () => {
    const built = buildPreviewSelection(
      previewInput({ mode: 'anomalies', anomalyLogIDs: [5, 8] })
    )
    assert.deepEqual(wire(built.selection), {
      reason: ' outage ',
      include_client_gone: false,
      log_ids: [5, 8],
    })
    assert.throws(
      () => buildPreviewSelection(previewInput({ mode: 'anomalies' })),
      /Select at least one record/
    )
  })
})

describe('candidate query', () => {
  const manual = {
    user_id: '',
    username: '',
    model_name: '',
    request_ids: '',
  }
  test('user ID wins the lookup key and text fields are trimmed', () => {
    assert.deepEqual(
      wire(
        buildCandidateQuery({
          range,
          manual: {
            ...manual,
            user_id: ' 42 ',
            model_name: ' gpt ',
            request_ids: 'RequestID\nreq-a\nreq-a\nreq-b',
          },
          includeGone: true,
        })
      ),
      {
        user_id: 42,
        start_timestamp: START,
        end_timestamp: START + 86399,
        model_name: 'gpt',
        request_ids: ['req-a', 'req-b'],
        include_client_gone: true,
      }
    )
  })
  test('username lookup sends an empty request ID list', () => {
    assert.deepEqual(
      wire(
        buildCandidateQuery({
          range,
          manual: { ...manual, username: ' alice ' },
          includeGone: false,
        })
      ),
      {
        username: 'alice',
        start_timestamp: START,
        end_timestamp: START + 86399,
        model_name: '',
        request_ids: [],
        include_client_gone: false,
      }
    )
  })
  test('exactly one of user ID and username is required', () => {
    const build = (patch: Partial<typeof manual>, r: RefundRange = range) =>
      buildCandidateQuery({
        range: r,
        manual: { ...manual, ...patch },
        includeGone: false,
      })
    assert.throws(() => build({}), /Enter either a user ID or a username/)
    assert.throws(
      () => build({ user_id: '1', username: 'a' }),
      /Enter either a user ID or a username/
    )
    assert.throws(() => build({ user_id: '1.5' }), /Invalid filter ID/)
    assert.throws(
      () => build({ username: 'a', request_ids: 'x'.repeat(129) }),
      /Invalid identifier list/
    )
    assert.throws(() => build({ username: 'a' }, {}), /Invalid refund time/)
  })
})

describe('billing anomaly query', () => {
  const base = {
    range,
    anomaly: '1',
    user_id: '',
    channel: '',
    model_name: '',
  }
  test('blank IDs are omitted and the model name is always sent', () => {
    assert.deepEqual(wire(buildAnomalyQuery(base)), {
      start_timestamp: START,
      end_timestamp: START + 86399,
      anomaly: 1,
      low_output: false,
      model_name: '',
    })
  })
  test('low-output scan sends anomaly 0 with the flag', () => {
    assert.deepEqual(
      wire(
        buildAnomalyQuery({
          ...base,
          anomaly: ANOMALY_LOW_OUTPUT,
          user_id: ' 7 ',
          channel: '168',
          model_name: ' claude ',
        })
      ),
      {
        start_timestamp: START,
        end_timestamp: START + 86399,
        anomaly: 0,
        low_output: true,
        user_id: 7,
        channel: 168,
        model_name: 'claude',
      }
    )
  })
  test('drilling into a user overrides the form value', () => {
    assert.equal(buildAnomalyQuery({ ...base, user_id: '7' }, '9').user_id, 9)
    assert.throws(() => buildAnomalyQuery(base, 'x'), /Invalid filter ID/)
    assert.throws(
      () => buildAnomalyQuery({ ...base, channel: '1.2' }),
      /Invalid filter ID/
    )
    assert.throws(
      () => buildAnomalyQuery({ ...base, range: {} }),
      /Invalid refund time range/
    )
  })
})

describe('refund error message', () => {
  const httpError = (data?: unknown) =>
    new AxiosError(
      'Request failed with status code 500',
      'ERR',
      undefined,
      {},
      {
        data,
        status: 500,
      } as AxiosResponse
    )
  test('HTTP failures show the server message or the fallback, never axios text', () => {
    assert.equal(
      refundErrorMessage(httpError({ message: 'boom' }), 'f'),
      'boom'
    )
    assert.equal(refundErrorMessage(httpError({ message: '' }), 'f'), 'f')
    assert.equal(refundErrorMessage(httpError({ message: 5 }), 'f'), 'f')
    assert.equal(refundErrorMessage(httpError(), 'f'), 'f')
  })
  test('validation and business errors keep their own message', () => {
    assert.equal(
      refundErrorMessage(new Error('Invalid filter ID'), 'f'),
      'Invalid filter ID'
    )
    assert.equal(refundErrorMessage('weird', 'f'), 'f')
  })
})

describe('execute with lost-response recovery', () => {
  const view = (status: RefundView['status']) =>
    ({ id: 'batch-1', status, quota: 10, count: 1 }) as RefundView
  const lost = new Error('network down')

  test('a normal response is returned without querying the batch', async () => {
    let queried = 0
    const result = await executeRefundWithRecovery(
      view('preview'),
      {
        execute: async () => view('executed'),
        get: async () => {
          queried += 1
          return view('executed')
        },
      },
      () => assert.fail('must not report a stale batch')
    )
    assert.equal(result.status, 'executed')
    assert.equal(queried, 0)
  })
  test('a lost response counts as success only when the batch is executed', async () => {
    const queriedIDs: string[] = []
    const result = await executeRefundWithRecovery(
      view('preview'),
      {
        execute: async () => {
          throw lost
        },
        get: async (id) => {
          queriedIDs.push(id)
          return view('executed')
        },
      },
      () => assert.fail('must not report a stale batch')
    )
    assert.equal(result.status, 'executed')
    assert.deepEqual(queriedIDs, ['batch-1'])
  })
  test('a batch still in preview is shown again and the original error is raised', async () => {
    const stale: RefundView[] = []
    await assert.rejects(
      executeRefundWithRecovery(
        view('preview'),
        {
          execute: async () => {
            throw lost
          },
          get: async () => view('preview'),
        },
        (current) => stale.push(current)
      ),
      (err) => err === lost
    )
    assert.equal(stale.length, 1)
    assert.equal(stale[0].status, 'preview')
  })
  test('when the batch cannot be queried the original error is raised', async () => {
    await assert.rejects(
      executeRefundWithRecovery(
        view('preview'),
        {
          execute: async () => {
            throw lost
          },
          get: async () => {
            throw new Error('also down')
          },
        },
        () => assert.fail('nothing to show')
      ),
      (err) => err === lost
    )
  })
})
