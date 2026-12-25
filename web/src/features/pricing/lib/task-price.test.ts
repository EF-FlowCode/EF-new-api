import assert from 'node:assert/strict'
import { describe, test } from 'node:test'
import type { PricingModel } from '../types'
import { isFlatTokenPriceModel } from './flat-token-price'
import { isTokenBasedModel } from './model-helpers'
import { getTaskCardRows, getTaskPriceRows, isTaskPricedModel } from './task-price'

// seedance-2.5: a ratio-mode model (fallback ratio 37.5) whose real price is
// the Doubao task rule; the market must not present it as a token price.
const model: PricingModel = {
  id: 1,
  model_name: 'seedance-2.5',
  quota_type: 0,
  model_ratio: 37.5,
  completion_ratio: 1,
  model_price: 0,
  enable_groups: ['0_Tools_Media'],
  task_price_examples: {
    doubao: [
      {
        label: '480p · 5s',
        facts: { resolution: '480p', seconds: 5 },
        amount: 2.5,
      },
      {
        label: '1080p · 5s',
        facts: { resolution: '1080p', seconds: 5 },
        amount: 10,
      },
    ],
  },
}

describe('task price', () => {
  test('同一分辨率示例价格一致时卡片按次显示，详情保留时长示例，价格不同时不合并', () => {
    const doubao = ['720p', '1080p', '4k', '720p'].map((resolution, i) => ({
      label: resolution + (i === 3 ? ' · 10s' : ' · 5s'),
      facts: { resolution, seconds: i === 3 ? 10 : 5 },
      amount: [1, 2, 3, 1][i],
    }))
    const video = {
      ...model,
      model_name: 'future-video-model',
      task_price_examples: { doubao },
    }
    const rows = getTaskCardRows(video, { groupRatioMultiplier: 0.5 })
    assert.deepEqual(
      rows.map((row) => [row.label, row.price, row.unit]),
      [
        ['720p', 0.5, 'call'],
        ['1080p', 1, 'call'],
        ['4K', 1.5, 'call'],
      ]
    )
    assert.equal(getTaskPriceRows(video).length, 4)
    doubao[3].amount = 2
    assert.deepEqual(getTaskCardRows(video, {}), getTaskPriceRows(video))
  })

  test('每个分辨率只有一个示例时无法判断与时长无关，保持原示例', () => {
    const video = {
      ...model,
      task_price_examples: {
        doubao: [
          { label: '480p · 5s', facts: { resolution: '480p', seconds: 5 }, amount: 1 },
          { label: '1080p · 5s', facts: { resolution: '1080p', seconds: 5 }, amount: 2 },
        ],
      },
    }
    assert.deepEqual(getTaskCardRows(video, {}), getTaskPriceRows(video))
  })

  test('多插件示例分别折叠，没有分辨率的示例保持原样', () => {
    const video = {
      ...model,
      task_price_examples: {
        doubao: [
          { label: '720p · 5s', facts: { resolution: '720p', seconds: 5 }, amount: 1 },
          { label: '720p · 10s', facts: { resolution: '720p', seconds: 10 }, amount: 1 },
        ],
        other: [{ label: '8s 1080p', facts: { seconds: 8 }, amount: 3 }],
      },
    }
    assert.deepEqual(
      getTaskCardRows(video, {}).map((row) => [row.label, row.unit]),
      [
        ['720p', 'call'],
        ['8s 1080p', undefined],
      ]
    )
  })

  test('a task-priced model is neither token-based nor a flat token price', () => {
    assert.equal(isTaskPricedModel(model), true)
    assert.equal(isTokenBasedModel(model), false)
    assert.equal(isFlatTokenPriceModel(model), false)
  })

  test('rows apply the group ratio to the pre-group amount', () => {
    const rows = getTaskPriceRows(model, { groupRatioMultiplier: 0.8 })
    assert.deepEqual(
      rows.map((row) => [row.label, row.price]),
      [
        ['480p · 5s', 2],
        ['1080p · 5s', 8],
      ]
    )
  })

  test('a model without examples keeps its token classification', () => {
    const plain = { ...model, task_price_examples: undefined }
    assert.equal(isTaskPricedModel(plain), false)
    assert.equal(isTokenBasedModel(plain), true)
    assert.deepEqual(getTaskPriceRows(plain), [])
  })

  test('per-second pricing replaces the example list', () => {
    const unit: PricingModel = {
      ...model,
      task_unit_pricing: {
        unit: 'second',
        dimension: 'resolution',
        sample_quantity: 5,
        rows: [
          { key: '480p', amount: 0.5 },
          { key: '1080p', amount: 2 },
        ],
      },
    }
    assert.equal(isTaskPricedModel(unit), true)
    assert.equal(isTokenBasedModel(unit), false)
    assert.deepEqual(
      getTaskPriceRows(unit, { groupRatioMultiplier: 2 }).map((row) => [
        row.label,
        row.price,
        row.unit,
      ]),
      [
        ['480p', 1, 'second'],
        ['1080p', 4, 'second'],
      ]
    )
  })

  test('per-call pricing by resolution replaces the example list', () => {
    const unit: PricingModel = {
      ...model,
      model_name: 'future-video-model',
      task_price_examples: undefined,
      task_unit_pricing: {
        unit: 'call',
        dimension: 'resolution',
        sample_quantity: 1,
        rows: [
          { key: '720p', amount: 1 },
          { key: '4k', amount: 3 },
        ],
      },
    }
    assert.equal(isTaskPricedModel(unit), true)
    assert.deepEqual(
      getTaskCardRows(unit, { groupRatioMultiplier: 0.5 }).map((row) => [
        row.label,
        row.price,
        row.unit,
      ]),
      [
        ['720p', 0.5, 'call'],
        ['4K', 1.5, 'call'],
      ]
    )
  })
})
