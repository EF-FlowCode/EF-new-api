import assert from 'node:assert/strict'
import { test } from 'node:test'
import {
  changedSettings,
  otherMethodsWithDetails,
  readNotificationSettings,
  settingsAfterSave,
  validateNotificationSettings,
} from './notification-settings'

test('改语言后重新读取资料，不影响未保存的改动', () => {
  const before = readNotificationSettings('{"record_ip_log":false}')
  const draft = { record_ip_log: true }
  const after = readNotificationSettings(
    '{"record_ip_log":false,"language":"ru"}'
  )
  assert.deepEqual(changedSettings(before, draft), draft)
  assert.deepEqual(changedSettings(after, draft), draft)
})

test('改回原值不算改动', () => {
  const saved = readNotificationSettings('{"gotify_priority":3}')
  assert.deepEqual(changedSettings(saved, { gotify_priority: 3 }), {})
})

test('保存后只留当前通知方式，Webhook 密钥留空沿用原值', () => {
  const saved = readNotificationSettings(
    '{"notify_type":"webhook","webhook_url":"https://a.test","webhook_secret":"s"}'
  )
  assert.equal(
    settingsAfterSave(saved, { ...saved, webhook_secret: '' }).webhook_secret,
    's'
  )

  const toEmail = { ...saved, notify_type: 'email' as const }
  assert.deepEqual(otherMethodsWithDetails(toEmail), ['webhook'])
  const result = settingsAfterSave(saved, toEmail)
  assert.equal(result.webhook_url, '')
  assert.equal(result.webhook_secret, '')
  assert.deepEqual(otherMethodsWithDetails(result), [])
})

test('必填和范围检查只针对当前方式', () => {
  const base = readNotificationSettings()
  assert.deepEqual(validateNotificationSettings(base), {})
  assert.deepEqual(
    Object.keys(
      validateNotificationSettings({
        ...base,
        notify_type: 'gotify',
        quota_warning_threshold: 0,
        token_quota_warning_percent: 101,
      })
    ).sort(),
    [
      'gotify_token',
      'gotify_url',
      'quota_warning_threshold',
      'token_quota_warning_percent',
    ]
  )
})
