import assert from 'node:assert/strict'
import { describe, test } from 'node:test'
import type { PricingModel } from '../types'
import { getDynamicPricingSummary } from './dynamic-price'
import { getFlatTokenPriceEntries } from './flat-token-price'

describe('pricing page labels', () => {
  const base: PricingModel = {
    id: 1,
    model_name: 'gpt-5.5',
    quota_type: 0,
    model_ratio: 1,
    completion_ratio: 1,
    enable_groups: ['default'],
    billing_mode: 'tiered_expr',
    billing_expr:
      'len <= 272000 ? tier("standard", p * 5 + c * 30 + cr * 0.5) : tier("long_context", p * 10 + c * 45 + cr * 1 + cc * 12.5 + cc1h * 15 + cc12h * 25)',
  }
  const labels = [
    'Cache Read',
    'Cache Write (5m/30m)',
    'Cache Write (1h)',
    'Cache Write (12h)',
  ]

  test('all tiers use the same cache labels regardless of model name', () => {
    for (const model_name of ['gpt-5.5', 'claude-x', 'my-alias']) {
      const summary = getDynamicPricingSummary(
        { ...base, model_name },
        { tokenUnit: 'M' }
      )
      assert.deepEqual(
        summary?.priceFields
          .filter((entry) => entry.variable.group === 'cache')
          .map((entry) => entry.shortLabel),
        labels
      )
    }
  })

  test('fixed token prices use the same labels', () => {
    const entries = getFlatTokenPriceEntries(
      {
        ...base,
        model_name: 'qwen3.6-plus',
        billing_mode: 'flat_price',
        billing_expr:
          'tier("default", p * 3 + c * 15 + cr * 0.3 + cc * 3.75 + cc1h * 6 + cc12h * 8)',
      },
      { tokenUnit: 'M', groupRatioMultiplier: 1 }
    )
    assert.deepEqual(
      entries
        .filter((entry) => entry.variable.group === 'cache')
        .map((entry) => entry.shortLabel),
      labels
    )
  })
})
