import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import { useSystemConfigStore } from '@/stores/system-config-store'
import {
  formatPaymentAmount,
  formatTopupQuota,
  parseUserIdInput,
  toTradeNoKeyword,
} from './lib'

describe('topup history formatting', () => {
  it('converts the amount to the balance unit, except Creem orders that store quota', () => {
    const { config } = useSystemConfigStore.getState()
    useSystemConfigStore.setState({
      config: {
        ...config,
        currency: {
          ...config.currency,
          quotaDisplayType: 'USD',
          quotaPerUnit: 500_000,
        },
      },
    })
    const digits = (text: string) => text.replace(/[^\d.]/g, '')
    assert.equal(
      digits(formatTopupQuota({ amount: 10, payment_method: 'alipay' })),
      '10'
    )
    assert.equal(
      digits(
        formatTopupQuota({
          amount: 5_000_000,
          payment_method: 'creem',
          payment_provider: 'creem',
        })
      ),
      '10'
    )
  })

  it('always shows two decimals for the payment amount', () => {
    assert.match(formatPaymentAmount(73), /73[.,]00/)
    assert.match(formatPaymentAmount(undefined), /0[.,]00/)
  })
})

describe('topup history search input', () => {
  it('matches trade numbers by prefix while typing', () => {
    assert.equal(toTradeNoKeyword(' USR7 '), 'USR7%')
    assert.equal(toTradeNoKeyword('USR%7'), 'USR%7')
    assert.equal(toTradeNoKeyword('U'), 'U')
    assert.equal(toTradeNoKeyword(''), '')
  })

  it('accepts plain and #-prefixed user ids only', () => {
    assert.equal(parseUserIdInput('2433'), 2433)
    assert.equal(parseUserIdInput(' #2433 '), 2433)
    assert.equal(parseUserIdInput(''), undefined)
    for (const value of ['0', 'abc', '12a', '##1', '99999999999999999999']) {
      assert.equal(parseUserIdInput(value), null, value)
    }
  })
})
