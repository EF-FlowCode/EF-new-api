// eflow: 前后端共用的旧日志计费过程夹具。后端 pkg/billingbreakdown 的
// BuildLegacyFormula（导出读不到 billing_breakdown 时用）读同一份 JSON，
// 两边对同一批样本必须得到相同的计费过程。
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { describe, test } from 'node:test'
import type { UsageLog } from '../data/schema'
import type { LogOtherData } from '../types'
import { buildBillingFormula } from './format'

type FixtureCase = {
  name: string
  log: Pick<
    UsageLog,
    'model_name' | 'prompt_tokens' | 'completion_tokens' | 'created_at'
  >
  expr?: string
  other: LogOtherData
  expected: unknown
}

const fixture = JSON.parse(
  readFileSync(new URL('./billing-formula-cases.json', import.meta.url), 'utf8')
) as { cases: FixtureCase[] }

const baseLog: UsageLog = {
  id: 1,
  user_id: 0,
  created_at: 0,
  type: 2,
  content: '',
  username: '',
  token_name: '',
  model_name: '',
  quota: 0,
  prompt_tokens: 0,
  completion_tokens: 0,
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

// 只比较 expected 里出现的字段；数组长度必须相同；数字容差 1e-9。
function assertPartial(path: string, expected: unknown, actual: unknown) {
  if (Array.isArray(expected)) {
    assert.ok(Array.isArray(actual), `${path}: want array`)
    assert.equal(actual.length, expected.length, `${path}: length`)
    expected.forEach((item, index) =>
      assertPartial(`${path}[${index}]`, item, actual[index])
    )
    return
  }
  if (expected !== null && typeof expected === 'object') {
    assert.ok(actual !== null && typeof actual === 'object', `${path}: object`)
    for (const [key, value] of Object.entries(expected)) {
      assertPartial(
        `${path}.${key}`,
        value,
        (actual as Record<string, unknown>)[key]
      )
    }
    return
  }
  if (typeof expected === 'number') {
    assert.equal(typeof actual, 'number', `${path}: number`)
    assert.ok(
      Math.abs((actual as number) - expected) <= 1e-9,
      `${path}: want ${expected}, got ${actual}`
    )
    return
  }
  assert.equal(actual, expected, path)
}

describe('billing formula shared fixture (frontend = backend)', () => {
  for (const testCase of fixture.cases) {
    test(testCase.name, () => {
      const other: LogOtherData = { ...testCase.other }
      if (testCase.expr) {
        other.expr_b64 = Buffer.from(testCase.expr).toString('base64')
      }
      const formula = buildBillingFormula(
        { ...baseLog, ...testCase.log },
        other
      )
      if (testCase.expected === null) {
        assert.equal(formula, null)
        return
      }
      assert.ok(formula)
      assertPartial('formula', testCase.expected, formula)
    })
  }
})
