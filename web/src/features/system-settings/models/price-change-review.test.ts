import assert from 'node:assert/strict'
import { describe, test } from 'node:test'
import { buildModelPriceChanges } from './price-change-review'

const json = (value: Record<string, unknown>) => JSON.stringify(value, null, 2)

describe('model price change review', () => {
  test('lists changed models with the absolute prices before and after', () => {
    const changes = buildModelPriceChanges(
      {
        ModelRatio: json({ 'gpt-a': 1.25, 'gpt-b': 2 }),
        CompletionRatio: json({ 'gpt-a': 8 }),
        ModelPrice: json({ 'image-a': 0.04 }),
      },
      {
        ModelRatio: json({ 'gpt-a': 1.5, 'gpt-b': 2 }),
        CompletionRatio: json({ 'gpt-a': 8 }),
        ModelPrice: json({ 'image-a': 0.05, 'new-a': 0.01 }),
      }
    )
    assert.deepEqual(
      changes.map((change) => change.model),
      ['gpt-a', 'image-a', 'new-a']
    )
    assert.deepEqual(changes[0].lines, [
      { label: 'Input price', before: '$2.5 / 1M', after: '$3 / 1M' },
      { label: 'Output price', before: '$20 / 1M', after: '$24 / 1M' },
    ])
    assert.deepEqual(changes[1].lines, [
      { label: 'Fixed price', before: '$0.04', after: '$0.05' },
    ])
    assert.deepEqual(changes[2].lines, [
      { label: 'Billing Mode', before: null, after: 'Per Request' },
      { label: 'Fixed price', before: null, after: '$0.01' },
    ])
  })

  test('shows expression and mode switches, ignores reformatting', () => {
    const expr = 'v2:(tier("default", p * 3 + c * 15)\n) / 1000000'
    const dynamic =
      'v2:hour("UTC") < 8 ? tier("night", 0.01) : tier("day", 0.02)'
    const changes = buildModelPriceChanges(
      {
        ModelRatio: '{"gpt-a":1.5}',
        BillingMode: json({ 'video-a': 'tiered_expr' }),
        BillingExpr: json({ 'video-a': dynamic }),
      },
      {
        ModelRatio: json({ 'gpt-a': 1.5 }),
        BillingMode: json({ 'video-a': 'flat_price' }),
        BillingExpr: json({ 'video-a': expr }),
      }
    )
    assert.equal(changes.length, 1)
    assert.equal(changes[0].model, 'video-a')
    assert.deepEqual(changes[0].lines, [
      {
        label: 'Billing Mode',
        before: 'Dynamic Pricing',
        after: 'Fixed token price',
      },
      { label: 'Billing expression', before: dynamic, after: null },
      { label: 'Input price', before: null, after: '$3 / 1M' },
      { label: 'Output price', before: null, after: '$15 / 1M' },
    ])
  })

  test('a deleted model price is listed as removed', () => {
    const changes = buildModelPriceChanges(
      { ModelPrice: json({ 'old-a': 0.02 }) },
      { ModelPrice: '{}' }
    )
    assert.deepEqual(changes, [
      {
        model: 'old-a',
        lines: [
          { label: 'Billing Mode', before: 'Per Request', after: null },
          { label: 'Fixed price', before: '$0.02', after: null },
        ],
      },
    ])
  })
})
