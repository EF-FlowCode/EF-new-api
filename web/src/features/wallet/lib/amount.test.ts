import assert from 'node:assert/strict'
import { afterEach, test } from 'node:test'
import {
  DEFAULT_CURRENCY_CONFIG,
  useSystemConfigStore,
} from '@/stores/system-config-store'
import {
  formatCreditedQuota,
  formatTopupAmount,
  getCreditedQuota,
  getPricingAmount,
  getTopupUnitSymbol,
} from './amount'

const t = (key: string, options?: Record<string, unknown>) =>
  key.replace('{{amount}}', String(options?.amount))

function setCurrency(patch: Partial<typeof DEFAULT_CURRENCY_CONFIG>) {
  useSystemConfigStore.getState().setConfig({
    currency: { ...DEFAULT_CURRENCY_CONFIG, ...patch },
  })
}

const digits = (text: string) => text.replace(/[^\d]/g, '')

afterEach(() => setCurrency({}))

test('汇率为 1：充值数量与到账额度写法完全相同', () => {
  setCurrency({ quotaDisplayType: 'CNY', usdExchangeRate: 1 })
  assert.equal(getTopupUnitSymbol(), '¥')
  assert.equal(
    formatTopupAmount(50, t),
    formatCreditedQuota(getCreditedQuota(50), t)
  )
})

test('汇率不为 1：数量写成美元，到账额度按站点货币', () => {
  setCurrency({ quotaDisplayType: 'CNY', usdExchangeRate: 7 })
  assert.equal(getTopupUnitSymbol(), '$')
  assert.match(formatTopupAmount(10, t), /\$/)
  assert.equal(digits(formatTopupAmount(10, t)), '10')
  assert.match(formatCreditedQuota(getCreditedQuota(10), t), /¥/)
  assert.equal(digits(formatCreditedQuota(getCreditedQuota(10), t)), '70')
})

test('TOKENS 模式：到账按整单位取整，估价先折成美元额度', () => {
  setCurrency({ quotaDisplayType: 'TOKENS' })
  assert.equal(getTopupUnitSymbol(), null)
  assert.equal(getCreditedQuota(1_200_000), 1_000_000)
  assert.equal(getPricingAmount(1_000_000), 2)
  assert.match(formatTopupAmount(1_000_000, t), /tokens$/)
})
