import assert from 'node:assert/strict'
import { describe, test } from 'node:test'
import { ENDPOINT_TYPES, QUOTA_TYPES } from '../constants'
import type { PricingModel } from '../types'
import {
  countModelsByEndpointType,
  filterByEndpointType,
  filterByQuotaType,
  getModelQuotaType,
} from './filters'

const models: PricingModel[] = [
  {
    id: 1,
    model_name: 'seed-a',
    model_ratio: 1,
    completion_ratio: 1,
    quota_type: 0,
    enable_groups: ['1_vip_china'],
    supported_endpoint_types: ['openai'],
  },
  {
    id: 2,
    model_name: 'chat-a',
    model_ratio: 1,
    completion_ratio: 1,
    quota_type: 0,
    enable_groups: ['1_vip_china'],
    supported_endpoint_types: ['openai'],
  },
]

describe('group endpoint overrides', () => {
  const overrides = {
    '1_vip_china': {
      type: 'openai',
      path: '/v1/chat/completions',
      method: 'POST',
    },
  }

  test('filters the whole selected group by its effective endpoint type', () => {
    assert.deepEqual(
      filterByEndpointType(models, 'openai', '1_vip_china', overrides),
      models
    )
    assert.deepEqual(
      filterByEndpointType(models, 'anthropic', '1_vip_china', overrides),
      []
    )
  })

  test('counts effective endpoint options consistently', () => {
    assert.equal(
      countModelsByEndpointType(models, 'openai', '1_vip_china', overrides),
      models.length
    )
    assert.equal(
      countModelsByEndpointType(
        models,
        ENDPOINT_TYPES.ALL,
        '1_vip_china',
        overrides
      ),
      models.length
    )
  })

  test('uses the OpenAI fallback when the selected group has no override', () => {
    assert.deepEqual(
      filterByEndpointType(models, 'openai', '0_Tools_WOS', overrides),
      models
    )
    assert.deepEqual(
      filterByEndpointType(models, 'anthropic', '0_Tools_WOS', overrides),
      []
    )
  })

  test('does not collapse a Claude model to the OpenAI fallback', () => {
    const claudeModel: PricingModel = {
      id: 3,
      model_name: 'claude-fable-5',
      model_ratio: 1,
      completion_ratio: 1,
      quota_type: 0,
      enable_groups: ['1_vip_claude_API2'],
      supported_endpoint_types: ['anthropic', 'openai'],
    }

    assert.deepEqual(
      filterByEndpointType([claudeModel], 'anthropic', '1_vip_claude_API2', {}),
      [claudeModel]
    )
    assert.equal(
      countModelsByEndpointType(
        [claudeModel],
        'openai',
        '1_vip_claude_API2',
        {}
      ),
      1
    )
  })
})

describe('quota type classification', () => {
  const base = { model_ratio: 0, completion_ratio: 0, enable_groups: [] }
  const expressionModel = (name: string, expr: string): PricingModel => ({
    ...base,
    id: name.length,
    model_name: name,
    quota_type: 0,
    billing_mode: 'tiered_expr',
    billing_expr: expr,
  })
  const perCall = expressionModel('per-call', 'v2:tier("call", 0.03)')
  const conditionalPerCall = expressionModel(
    'conditional-per-call',
    'v2:len <= 1000 ? tier("short", 0.01) : tier("long", 0.02)'
  )
  const tokens = expressionModel(
    'tokens',
    'v2:(tier("base", p * 2 + c * 10)\n) / 1000000'
  )
  const mixed = expressionModel(
    'mixed',
    'v2:len <= 1000 ? tier("short", 0.01) : tier("long", p * 2 / 1000000)'
  )
  const perSecond = expressionModel(
    'per-second',
    'v2:tier("video", u("seconds") * 0.01)'
  )
  const fixedPrice: PricingModel = {
    ...base,
    id: 9,
    model_name: 'fixed',
    quota_type: 1,
  }

  test('dynamic expressions with only fixed tiers count as per-request', () => {
    assert.equal(getModelQuotaType(perCall), QUOTA_TYPES.REQUEST)
    assert.equal(getModelQuotaType(conditionalPerCall), QUOTA_TYPES.REQUEST)
    assert.equal(getModelQuotaType(tokens), QUOTA_TYPES.TOKEN)
    assert.equal(getModelQuotaType(mixed), QUOTA_TYPES.TOKEN)
    assert.equal(getModelQuotaType(perSecond), QUOTA_TYPES.TOKEN)
    assert.equal(getModelQuotaType(fixedPrice), QUOTA_TYPES.REQUEST)
    assert.deepEqual(
      filterByQuotaType(
        [perCall, tokens, mixed, fixedPrice],
        QUOTA_TYPES.REQUEST
      ).map((model) => model.model_name),
      ['per-call', 'fixed']
    )
  })
})
