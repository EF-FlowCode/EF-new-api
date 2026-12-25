import assert from 'node:assert/strict'
import { describe, test } from 'node:test'
import type { PricingModel } from '../types'
import {
  getDynamicDisplayGroupRatio,
  getDynamicPricingSummary,
  formatDynamicUnitPrice,
  scheduleRows,
} from './dynamic-price'

const model: PricingModel = {
  id: 1,
  model_name: 'gpt-5.6-sol',
  quota_type: 0,
  model_ratio: 1,
  completion_ratio: 1,
  enable_groups: ['default'],
  billing_mode: 'tiered_expr',
  billing_expr:
    'len <= 272000 ? tier("standard", p * 5 + c * 30 + cr * 0.5) : tier("long_context", p * 10 + c * 45 + cr * 1 + cc * 12.5)',
}

describe('getDynamicPricingSummary', () => {
  const scheduled = (cost: string) => ({
    ...model,
    billing_expr: `v2:(
      weekday("Asia/Shanghai") >= 1 && weekday("Asia/Shanghai") <= 5 &&
      ((hour("Asia/Shanghai") >= 9 && hour("Asia/Shanghai") < 12) ||
       (hour("Asia/Shanghai") >= 14 && hour("Asia/Shanghai") < 18))
      ? tier("busy", (${cost}) * 2)
      : tier("idle", ${cost})
    ) / 1000000`,
  })

  test('weekday pricing uses Shanghai time, including both peak boundaries and weekends', () => {
    for (const [time, index] of [
      ['2026-12-14T08:59', 2],
      ['2026-12-14T09:00', 0],
      ['2026-12-14T11:59', 0],
      ['2026-12-14T12:00', 2],
      ['2026-12-18T13:59', 2],
      ['2026-12-18T14:00', 1],
      ['2026-12-18T17:59', 1],
      ['2026-12-18T18:00', 2],
      ['2026-12-19T10:00', 2],
      ['2026-12-20T15:00', 2],
    ] as const) {
      const summary = getDynamicPricingSummary(
        scheduled('p * 1 + c * 4 + cr * 0.02'),
        {
          tokenUnit: 'M',
          now: new Date(time + ':00+08:00'),
        }
      )
      assert.equal(summary?.schedule?.activeIndex, index, time)
      assert.equal(summary?.tier?.label, index === 2 ? 'idle' : 'busy')
      assert.equal(summary?.timePricing?.currentMultiplier, index === 2 ? 1 : 2)
    }
  })

  test('every scheduled price uses the group and token unit exactly once', () => {
    for (const [p, c, cr] of [
      [1, 4, 0.02],
      [1.5, 4.5, 0.15],
      [4.5, 13.5, 0.45],
    ]) {
      const price = scheduled(`p * ${p} + c * ${c} + cr * ${cr}`)
      for (const ratio of [0, 0.2, 0.65]) {
        for (const tokenUnit of ['M', 'K'] as const) {
          const options = {
            tokenUnit,
            groupRatioMultiplier: ratio,
            now: new Date('2026-12-18T06:00:00Z'),
          }
          const result = getDynamicPricingSummary(price, options)
          assert.ok(result?.schedule)
          const rows = scheduleRows(result.schedule, options)
          assert.deepEqual(
            rows.map((row) => row.active),
            [false, true, false]
          )
          assert.deepEqual(
            rows.map((row) => row.multiplier),
            [2, 2, 1]
          )
          assert.deepEqual(rows[1].entries, [
            ...result.primaryEntries,
            ...result.secondaryEntries,
          ])
          for (const [i, row] of rows.entries()) {
            assert.deepEqual(
              row.entries.map((entry) => entry.formatted),
              [p, c, cr].map((value) =>
                formatDynamicUnitPrice(value * (i === 2 ? 1 : 2), options)
              )
            )
          }
        }
      }
    }
  })

  test('do not present unsupported weekday branches as identical token tiers', () => {
    const expression = scheduled('p * 1 + c * 4').billing_expr
    for (const billing_expr of [
      expression.replace('p * 1', 'p * 9'),
      expression.replace('* 2)', '* param("multiplier"))'),
      expression.replace('Asia/Shanghai', 'UTC'),
      expression.replace('((hour', '(hour').replace('18))', '18)'),
    ]) {
      const result = getDynamicPricingSummary(
        { ...model, billing_expr },
        { tokenUnit: 'M' }
      )
      assert.equal(result?.isSpecialExpression, true)
    }
  })

  test('preserves every tier and the union of their price fields', () => {
    const summary = getDynamicPricingSummary(model, { tokenUnit: 'M' })

    assert.ok(summary)
    assert.equal(summary.tierRows.length, 2)
    assert.deepEqual(
      summary.tierRows.map((row) => row.tier.label),
      ['standard', 'long_context']
    )
    assert.deepEqual(
      summary.priceFields.map((entry) => entry.field),
      ['inputPrice', 'outputPrice', 'cacheReadPrice', 'cacheCreatePrice']
    )

    const standard = new Map(
      summary.tierRows[0].entries.map((entry) => [entry.field, entry.value])
    )
    const longContext = new Map(
      summary.tierRows[1].entries.map((entry) => [entry.field, entry.value])
    )

    assert.equal(standard.has('cacheCreatePrice'), false)
    assert.equal(longContext.get('cacheCreatePrice'), 12.5)
  })

  test('combines the active time multiplier with a zero group ratio', () => {
    const zeroRatioModel: PricingModel = {
      ...model,
      enable_groups: ['3_welfare_china'],
      group_ratio: { '3_welfare_china': 0 },
      billing_expr:
        'tier("base", p * 5 + c * 30) * (hour("Asia/Shanghai") >= 8 && hour("Asia/Shanghai") < 22 ? 2 : 1)',
    }
    const groupRatio = getDynamicDisplayGroupRatio(
      zeroRatioModel,
      '3_welfare_china'
    )
    const summary = getDynamicPricingSummary(zeroRatioModel, {
      tokenUnit: 'M',
      groupRatioMultiplier: groupRatio,
      now: new Date('2026-08-31T12:00:00Z'),
    })

    assert.equal(groupRatio, 0)
    assert.equal(summary?.timePricing?.currentMultiplier, 2)
    assert.equal(summary?.currentEffectiveMultiplier, 0)
  })

  test('falls back to one only when the group ratio is missing', () => {
    assert.equal(getDynamicDisplayGroupRatio(model, 'default'), 1)
  })
})
