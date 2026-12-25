import assert from 'node:assert/strict'
import { afterEach, describe, test } from 'node:test'
import {
  DEFAULT_CURRENCY_CONFIG,
  useSystemConfigStore,
} from '@/stores/system-config-store'
import { numberStat, quotaStat } from './stat-value'

function setCurrency(patch: Partial<typeof DEFAULT_CURRENCY_CONFIG>) {
  useSystemConfigStore.getState().setConfig({
    currency: { ...DEFAULT_CURRENCY_CONFIG, ...patch },
  })
}

afterEach(() => setCurrency({}))

describe('numberStat', () => {
  test('一百万以下显示完整数字，不带 full', () => {
    assert.deepEqual(numberStat(0), { text: '0' })
    assert.equal(numberStat(999_999, 'zh').full, undefined)
  })

  test('十位数缩写，并保留完整值', () => {
    const stat = numberStat(2_420_907_694, 'zh')
    assert.equal(stat.text, '24.21亿')
    assert.equal(stat.full?.replace(/\D/g, ''), '2420907694')
  })

  test('没有数据时不显示成 0', () => {
    assert.deepEqual(numberStat(undefined), { text: '—' })
    assert.deepEqual(numberStat(Number.NaN), { text: '—' })
  })
})

describe('quotaStat', () => {
  test('大额按显示货币换算后缩写', () => {
    setCurrency({ quotaDisplayType: 'CNY', usdExchangeRate: 7 })
    const { quotaPerUnit } = DEFAULT_CURRENCY_CONFIG
    // 200,000 USD × 7 = 1,400,000 CNY
    const stat = quotaStat(200_000 * quotaPerUnit, 'zh')
    assert.equal(stat.text, '¥140万')
    assert.equal(stat.full?.replace(/\D/g, ''), '1400000')
    // 负数的符号在货币符号前
    assert.equal(quotaStat(-200_000 * quotaPerUnit, 'zh').text, '-¥140万')
  })

  test('普通金额不缩写', () => {
    setCurrency({ quotaDisplayType: 'CNY', usdExchangeRate: 1 })
    const stat = quotaStat(511.95 * DEFAULT_CURRENCY_CONFIG.quotaPerUnit, 'zh')
    assert.equal(stat.full, undefined)
    assert.match(stat.text, /511\.95/)
  })

  test('按 Token 显示时没有货币符号', () => {
    setCurrency({ quotaDisplayType: 'TOKENS' })
    assert.equal(quotaStat(2_000_000, 'en').text, '2M')
  })
})
