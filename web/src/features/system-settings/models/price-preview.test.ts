import assert from 'node:assert/strict'
import { test } from 'node:test'
import { parseFlatTokenPriceExpr } from '@/features/pricing/lib/flat-token-price'
import { parseOptions } from './price-change-review'
import {
  prepareSync,
  priceDelta,
  validSample,
  previewRule,
} from './price-preview'
import {
  PRICING_OPTION_KEYS,
  type PricingOptionRecords,
} from './upstream-ratio-sync-helpers'

const initial = () =>
  Object.fromEntries(
    PRICING_OPTION_KEYS.map((key) => [key, {}])
  ) as PricingOptionRecords

test('currency conversion never compounds or changes relative factors', () => {
  const current = initial()
  current.ModelPrice.a = 0
  const source = {
    a: { model_price: 14 },
    b: { model_ratio: 7, completion_ratio: 10 },
    c: {
      billing_mode: 'flat_price',
      billing_expr: 'tier("default", p * 7 + c * 14)',
    },
  }
  const plan = prepareSync(current, source, 7)
  assert.equal(plan.next.ModelPrice.a, 2)
  assert.equal(plan.protectedModels.has('a'), true)
  assert.equal(plan.next.ModelRatio.b, 1)
  assert.equal(plan.next.CompletionRatio.b, 10)
  const prices = parseFlatTokenPriceExpr(String(plan.selected.c.billing_expr))
  assert.equal(prices?.inputPrice, '1')
  assert.equal(prices?.outputPrice, '2')
  assert.equal(prepareSync(current, source, 7).selected.a.model_price, 2)
  assert.equal(prepareSync(current, source, 1).selected.a.model_price, 14)
  assert.equal(current.ModelPrice.a, 0)
  assert.equal(source.b.model_ratio, 7)
})

test('an incomplete quote is isolated without clearing the existing price', () => {
  const current = initial()
  current.ModelPrice.old = 10
  const source = {
    old: { billing_mode: 'tiered_expr' },
    bad: { model_ratio: -1 },
    incomplete: { completion_ratio: 1 },
    good: { model_price: 0.1 },
  }
  const result = prepareSync(current, source, 1)
  assert.deepEqual(result.invalid, ['old', 'bad', 'incomplete'])
  assert.equal(result.next.ModelPrice.old, 10)
  assert.equal(result.next.ModelPrice.good, 0.1)
  assert.equal(prepareSync(current, source, 0).invalid.length, 4)
})

test('preview discriminates explicit zero, unset and input limits', () => {
  const data = parseOptions({ ModelPrice: '{"paid":0}' })
  assert.equal(previewRule(data, 'paid').mode, 'price')
  assert.equal(previewRule(data, 'unset').mode, 'missing')
  assert.equal(priceDelta(2, 3), '+50.00%')
  assert.equal(priceDelta(2, 1), '-50.00%')
  assert.equal(priceDelta(0, 1), '—')
  assert.equal(validSample({ input: 10, output: 1, cached: 11 }), false)
})
