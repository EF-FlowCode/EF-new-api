import assert from 'node:assert/strict'
import { describe, test } from 'node:test'
import type { UsageLog } from '../data/schema'
import type { BillingBreakdown, LogOtherData } from '../types'
import {
  buildBillingFormula,
  computeCacheHitRate,
  formulaToBreakdown,
  getBillingBreakdown,
  getBreakdownPerLabel,
  resolveBillingProcess,
} from './format'

const breakdown: BillingBreakdown = {
  v: 1,
  mode: 'ratio',
  items: [
    {
      key: 'p',
      label: 'Input',
      qty: 1000,
      unit: 'tokens',
      price: 2,
      per: 1_000_000,
      amount: 0.002,
    },
  ],
  subtotal: 0.002,
  group_ratio: 1,
  total: 0.002,
  quota_per_unit: 500000,
  quota: 1000,
}

describe('billing breakdown recorded at settlement', () => {
  test('is preferred when present with a known version', () => {
    const other: LogOtherData = { billing_breakdown: breakdown }
    assert.equal(getBillingBreakdown(other), breakdown)
  })

  test('falls back to the rebuilt formula for old or unknown records', () => {
    assert.equal(getBillingBreakdown(null), null)
    assert.equal(getBillingBreakdown({}), null)
    assert.equal(
      getBillingBreakdown({ billing_breakdown: { ...breakdown, v: 2 } }),
      null
    )
  })

  test('labels the unit price denominator', () => {
    assert.equal(getBreakdownPerLabel(1_000_000), '/M')
    assert.equal(getBreakdownPerLabel(1000), '/1K')
    assert.equal(getBreakdownPerLabel(1), '')
  })
})

describe('old logs are rebuilt into the same structure', () => {
  const log: UsageLog = {
    id: 1,
    user_id: 0,
    created_at: 0,
    type: 2,
    content: '',
    username: '',
    token_name: '',
    model_name: 'kimi-k2.6',
    quota: 7227,
    prompt_tokens: 3754,
    completion_tokens: 1970,
    use_time: 0,
    is_stream: false,
    channel: 0,
    channel_name: '',
    token_id: 0,
    group: '',
    ip: '',
    other: '',
    request_id: '',
  }
  const other: LogOtherData = {
    model_ratio: 3.25,
    completion_ratio: 4.153846153846154,
    cache_tokens: 1024,
    cache_ratio: 0.2,
    group_ratio: 0.2,
    user_group_ratio: -1,
  }

  test('recorded breakdown wins over the rebuilt formula', () => {
    const process = resolveBillingProcess(log, {
      ...other,
      billing_breakdown: breakdown,
    })
    assert.equal(process?.source, 'recorded')
    assert.equal(process?.breakdown, breakdown)
  })

  test('recorded breakdown still shows the cache hit rate', () => {
    const process = resolveBillingProcess(log, {
      ...other,
      billing_breakdown: breakdown,
    })
    assert.equal(process?.cacheHitRate, 1024 / 3754)
    assert.equal(process?.cacheHitRate, computeCacheHitRate(log, other))
    assert.equal(
      resolveBillingProcess(log, {
        billing_breakdown: breakdown,
      })?.cacheHitRate,
      null
    )
  })

  test('rebuilds from the values recorded at the time', () => {
    const process = resolveBillingProcess(log, other)
    const formula = buildBillingFormula(log, other)
    assert.ok(process && formula)
    assert.equal(process.source, 'reconstructed')
    assert.deepEqual(
      process.breakdown.items.map((item) => [item.key, item.qty, item.price]),
      formula.terms.map((term) => [
        term.varName,
        term.tokens,
        term.pricePerMillionUSD,
      ])
    )
    assert.equal(process.breakdown.group_ratio, 0.2)
    assert.ok(Math.abs(process.breakdown.total - formula.totalUSD) < 1e-12)
    assert.equal(process.cacheHitRate, formula.cacheHitRate)
    assert.deepEqual(formulaToBreakdown(formula), process.breakdown)
  })

  test('nothing is guessed when the log has no billing fields', () => {
    assert.equal(resolveBillingProcess(log, {}), null)
    assert.equal(resolveBillingProcess(log, null), null)
  })
})
