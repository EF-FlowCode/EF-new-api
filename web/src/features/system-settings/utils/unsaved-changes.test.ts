import assert from 'node:assert/strict'
import { test } from 'node:test'
import {
  createUnsavedRegistry,
  hasUnsavedChanges,
  isDirtyAgainstSaved,
} from './unsaved-changes'

test('a form that still shows the saved values has no unsaved changes', () => {
  assert.equal(
    hasUnsavedChanges(
      { RetryTimes: 3, DemoSiteEnabled: false, list: ['a', 'b'] },
      { RetryTimes: 3, DemoSiteEnabled: false, list: ['a', 'b'] }
    ),
    false
  )
})

test('editing a switch, a number or a list counts as unsaved', () => {
  const saved = { RetryTimes: 3, DemoSiteEnabled: false, list: ['a', 'b'] }

  assert.equal(
    hasUnsavedChanges({ ...saved, DemoSiteEnabled: true }, saved),
    true
  )
  assert.equal(hasUnsavedChanges({ ...saved, RetryTimes: 4 }, saved), true)
  assert.equal(hasUnsavedChanges({ ...saved, list: ['a'] }, saved), true)
})

test('dotted option keys compare equal whether the form holds them flat or nested', () => {
  const saved = {
    'checkin_setting.enabled': false,
    'checkin_setting.min_quota': 1000,
  }

  // react-hook-form 注册带点号的字段后，表单值里同时有扁平 key 和嵌套结构
  assert.equal(
    hasUnsavedChanges(
      { ...saved, checkin_setting: { enabled: false, min_quota: 1000 } },
      saved
    ),
    false
  )
  assert.equal(
    hasUnsavedChanges(
      { ...saved, checkin_setting: { enabled: true, min_quota: 1000 } },
      saved
    ),
    true
  )
})

test('a number typed back to its saved value is not a change', () => {
  assert.equal(hasUnsavedChanges({ RetryTimes: '3' }, { RetryTimes: 3 }), false)
  assert.equal(hasUnsavedChanges({ RetryTimes: '4' }, { RetryTimes: 3 }), true)
  assert.equal(hasUnsavedChanges({ RetryTimes: '' }, { RetryTimes: 0 }), true)
})

test('an untouched optional field is not a change', () => {
  assert.equal(hasUnsavedChanges({ Footer: '' }, {}), false)
  assert.equal(hasUnsavedChanges({ Footer: undefined }, { Footer: '' }), false)
  assert.equal(hasUnsavedChanges({ Port: Number.NaN }, { Port: null }), false)
  assert.equal(hasUnsavedChanges({ Footer: 'x' }, {}), true)
  assert.equal(hasUnsavedChanges(undefined, undefined), false)
})

test('the registry reports unsaved changes while any form is dirty', () => {
  const registry = createUnsavedRegistry()
  let notifications = 0
  const unsubscribe = registry.subscribe(() => {
    notifications += 1
  })

  assert.equal(registry.hasUnsaved(), false)

  registry.set('quota', true)
  registry.set('pricing', true)
  assert.equal(registry.hasUnsaved(), true)
  assert.equal(notifications, 1)

  registry.set('quota', false)
  assert.equal(registry.hasUnsaved(), true)
  assert.equal(notifications, 1)

  registry.set('pricing', false)
  assert.equal(registry.hasUnsaved(), false)
  assert.equal(notifications, 2)

  unsubscribe()
  registry.set('quota', true)
  assert.equal(notifications, 2)
})

test('the registry counts successful saves and notifies on each one', () => {
  const registry = createUnsavedRegistry()
  let notifications = 0
  registry.subscribe(() => {
    notifications += 1
  })

  assert.equal(registry.savedCount(), 0)
  registry.markSaved()
  registry.markSaved()
  assert.equal(registry.savedCount(), 2)
  assert.equal(notifications, 2)
})

test('the values of a successful save count as saved until they are edited again', () => {
  // 密钥保存后后端不回传：默认值还是空，但刚保存的值不该再算未保存
  const defaults = { WorkerUrl: 'https://w.example.com', WorkerValidKey: '' }
  const submitted = { ...defaults, WorkerValidKey: 'secret' }

  assert.equal(isDirtyAgainstSaved(submitted, defaults, undefined), true)
  assert.equal(isDirtyAgainstSaved(submitted, defaults, submitted), false)
  assert.equal(
    isDirtyAgainstSaved(
      { ...submitted, WorkerUrl: 'https://x.example.com' },
      defaults,
      submitted
    ),
    true
  )
  assert.equal(isDirtyAgainstSaved(defaults, defaults, submitted), false)
})
