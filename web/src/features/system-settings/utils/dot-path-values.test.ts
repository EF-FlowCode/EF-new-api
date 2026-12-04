import assert from 'node:assert/strict'
import { test } from 'node:test'
import {
  changedOptionEntries,
  expandDotPaths,
  flattenValues,
} from './dot-path-values'

test('expandDotPaths turns dotted option keys into nested form values', () => {
  assert.deepEqual(
    expandDotPaths({
      QuotaForNewUser: 100,
      'grok.violation_deduction_enabled': true,
      'grok.violation_deduction_amount': 0.05,
      legal: { user_agreement: 'a' },
    }),
    {
      QuotaForNewUser: 100,
      grok: {
        violation_deduction_enabled: true,
        violation_deduction_amount: 0.05,
      },
      legal: { user_agreement: 'a' },
    }
  )
  assert.equal(expandDotPaths(undefined), undefined)
})

test('flattenValues is the inverse and keeps arrays as one value', () => {
  assert.deepEqual(
    flattenValues({
      a: { b: 1, c: { d: 'x' } },
      list: [1, 2],
      plain: false,
    }),
    { 'a.b': 1, 'a.c.d': 'x', list: [1, 2], plain: false }
  )
})

test('changedOptionEntries reports only the options that differ from the saved values', () => {
  const defaults = {
    'grok.violation_deduction_enabled': true,
    'grok.violation_deduction_amount': 0.05,
  }

  // 这正是原来保存不了的情况：表单值是嵌套的，改了金额
  assert.deepEqual(
    changedOptionEntries(
      {
        grok: {
          violation_deduction_enabled: true,
          violation_deduction_amount: 0.07,
        },
      },
      defaults
    ),
    [{ key: 'grok.violation_deduction_amount', value: 0.07 }]
  )

  assert.deepEqual(
    changedOptionEntries(
      {
        grok: {
          violation_deduction_enabled: true,
          violation_deduction_amount: 0.05,
        },
      },
      defaults
    ),
    []
  )
})

test('changedOptionEntries never submits a missing value', () => {
  // 后端对空值报「设置值不能为空」并拒绝整批保存
  assert.deepEqual(
    changedOptionEntries(
      {
        performance_setting: {
          disk_cache_path: undefined,
          monitor_enabled: true,
        },
      },
      {
        'performance_setting.disk_cache_path': '/tmp',
        'performance_setting.monitor_enabled': false,
        'performance_setting.monitor_cpu_threshold': 90,
      }
    ),
    [{ key: 'performance_setting.monitor_enabled', value: true }]
  )
})
