import assert from 'node:assert/strict'
import { describe, test } from 'node:test'
import {
  billingAnomalyConditionsSchema,
  CANDIDATE_QUERY_FIELDS,
  defaultBillingAnomalyConditions,
  defaultRefundConditions,
  FILTER_PREVIEW_FIELDS,
  refundConditionsSchema,
  type RefundConditions,
} from './refund-conditions'
import {
  buildAnomalyQuery,
  buildCandidateQuery,
  buildRefundFilter,
} from './refund-requests'

const now = new Date(2026, 10, 13, 15, 4, 5, 678)
const base = () => defaultRefundConditions('', now)

// Paths the schema complains about, limited to the fields one action validates.
function issues(values: RefundConditions, fields: readonly string[]) {
  const result = refundConditionsSchema.safeParse(values)
  if (result.success) return []
  return result.error.issues
    .map((issue) => issue.path.join('.'))
    .filter((path) => fields.includes(path))
}
const throws = (action: () => unknown) => {
  try {
    action()
    return false
  } catch {
    return true
  }
}

describe('refund condition defaults', () => {
  test('the default range is today in whole seconds', () => {
    const { range } = base()
    assert.equal(range.start?.getTime(), new Date(2026, 10, 13).getTime())
    assert.equal(
      range.end?.getTime(),
      new Date(2026, 10, 13, 23, 59, 59, 0).getTime()
    )
  })
  test('defaults keep the low-output limit of 1 and the remembered groups', () => {
    const values = defaultRefundConditions('embed, rerank', now)
    assert.equal(values.lowOutput, true)
    assert.equal(values.maxOutput, '1')
    assert.equal(values.excludeGroups, 'embed, rerank')
    assert.equal(values.includeGone, false)
    assert.equal(values.reason, '')
  })
  test('default filter conditions build a request as they are', () => {
    assert.deepEqual(issues(base(), FILTER_PREVIEW_FIELDS), [])
    assert.doesNotThrow(() => buildRefundFilter(base()))
  })
})

describe('form validation agrees with the request builders', () => {
  const filterCases: ((values: RefundConditions) => void)[] = [
    () => {},
    (v) => (v.range = {}),
    (v) => (v.range = { start: v.range.end, end: v.range.start }),
    (v) => (v.filter.channel = '1.5'),
    (v) => (v.filter.channel = '168'),
    (v) => (v.filter.user_id = '-1'),
    (v) => (v.maxOutput = ''),
    (v) => (v.maxOutput = '0'),
    (v) => {
      v.lowOutput = false
      v.maxOutput = ''
    },
    (v) => (v.excludeGroups = 'x'.repeat(65)),
    (v) => (v.excludeGroups = 'a b,c'),
  ]
  test('filter preview: the form blocks exactly what the builder rejects', () => {
    for (const [index, mutate] of filterCases.entries()) {
      const values = base()
      mutate(values)
      assert.equal(
        issues(values, FILTER_PREVIEW_FIELDS).length > 0,
        throws(() => buildRefundFilter(values)),
        `filter case ${index}`
      )
    }
  })

  const manualCases: ((values: RefundConditions) => void)[] = [
    () => {},
    (v) => (v.manual.user_id = '42'),
    (v) => (v.manual.user_id = ' 42 '),
    (v) => (v.manual.username = 'alice'),
    (v) => {
      v.manual.user_id = '42'
      v.manual.username = 'alice'
    },
    (v) => (v.manual.user_id = '4.2'),
    (v) => {
      v.manual.username = 'alice'
      v.manual.request_ids = 'x'.repeat(129)
    },
    (v) => {
      v.manual.username = 'alice'
      v.range = {}
    },
    // Filter-only fields must not block loading candidates.
    (v) => {
      v.manual.username = 'alice'
      v.maxOutput = ''
      v.filter.channel = 'bad'
    },
  ]
  test('candidate load: the form blocks exactly what the builder rejects', () => {
    for (const [index, mutate] of manualCases.entries()) {
      const values = base()
      mutate(values)
      assert.equal(
        issues(values, CANDIDATE_QUERY_FIELDS).length > 0,
        throws(() => buildCandidateQuery(values)),
        `manual case ${index}`
      )
    }
  })
  test('manual-only fields do not block a filter preview', () => {
    // No user is entered in the manual tab by default.
    assert.equal(
      throws(() => buildCandidateQuery(base())),
      true
    )
    assert.deepEqual(issues(base(), FILTER_PREVIEW_FIELDS), [])
  })

  test('billing anomalies: the form blocks exactly what the builder rejects', () => {
    const cases: ((
      values: ReturnType<typeof defaultBillingAnomalyConditions>
    ) => void)[] = [
      () => {},
      (v) => (v.range = {}),
      (v) => (v.user_id = ' 7 '),
      (v) => (v.user_id = 'x'),
      (v) => (v.channel = '1.5'),
      (v) => (v.anomaly = 'low_output'),
    ]
    for (const [index, mutate] of cases.entries()) {
      const values = defaultBillingAnomalyConditions(now)
      mutate(values)
      assert.equal(
        !billingAnomalyConditionsSchema.safeParse(values).success,
        throws(() => buildAnomalyQuery(values)),
        `anomaly case ${index}`
      )
    }
  })
})
