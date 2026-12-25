import {
  DEFAULT_QUOTA_WARNING_THRESHOLD,
  DEFAULT_TOKEN_QUOTA_WARNING_PERCENT,
} from '../constants'
import type { NotifyType, UserSettings } from '../types'
import { parseUserSettings } from './format'

/** 通知与偏好表单的全部字段；与 PUT /api/user/setting 的请求体一致。 */
export type NotificationSettings = Required<Omit<UserSettings, 'language'>>

export type NotificationErrors = Partial<
  Record<keyof NotificationSettings, string>
>

export function readNotificationSettings(
  setting?: string
): NotificationSettings {
  const parsed = parseUserSettings(setting)
  return {
    notify_type: parsed.notify_type || 'email',
    quota_warning_threshold:
      parsed.quota_warning_threshold ?? DEFAULT_QUOTA_WARNING_THRESHOLD,
    notification_email: parsed.notification_email ?? '',
    webhook_url: parsed.webhook_url ?? '',
    webhook_secret: parsed.webhook_secret ?? '',
    bark_url: parsed.bark_url ?? '',
    gotify_url: parsed.gotify_url ?? '',
    gotify_token: parsed.gotify_token ?? '',
    gotify_priority: parsed.gotify_priority ?? 5,
    accept_unset_model_ratio_model:
      parsed.accept_unset_model_ratio_model || false,
    record_ip_log: parsed.record_ip_log || false,
    upstream_model_update_notify_enabled:
      parsed.upstream_model_update_notify_enabled || false,
    token_quota_warning_disabled: parsed.token_quota_warning_disabled || false,
    token_quota_warning_percent:
      parsed.token_quota_warning_percent ?? DEFAULT_TOKEN_QUOTA_WARNING_PERCENT,
    token_quota_warning_amount: parsed.token_quota_warning_amount ?? 0,
  }
}

/** 只保留与已保存值不同的字段；空对象表示没有改动。 */
export function changedSettings(
  saved: NotificationSettings,
  draft: Partial<NotificationSettings>
): Partial<NotificationSettings> {
  return Object.fromEntries(
    Object.entries(draft).filter(
      ([key, value]) => saved[key as keyof NotificationSettings] !== value
    )
  )
}

const METHOD_FIELDS: Record<NotifyType, (keyof NotificationSettings)[]> = {
  email: ['notification_email'],
  webhook: ['webhook_url', 'webhook_secret'],
  bark: ['bark_url'],
  gotify: ['gotify_url', 'gotify_token'],
}

/** 除当前方式外，还有哪些方式填了内容（后端保存时会清掉它们）。 */
export function otherMethodsWithDetails(
  settings: NotificationSettings
): NotifyType[] {
  return (Object.keys(METHOD_FIELDS) as NotifyType[]).filter(
    (method) =>
      method !== settings.notify_type &&
      METHOD_FIELDS[method].some((field) => settings[field] !== '')
  )
}

/** 后端 UpdateUserSetting 保存后的实际结果：只留当前方式，Webhook 密钥留空时沿用原值。 */
export function settingsAfterSave(
  saved: NotificationSettings,
  submitted: NotificationSettings
): NotificationSettings {
  const type = submitted.notify_type
  return {
    ...submitted,
    notification_email: type === 'email' ? submitted.notification_email : '',
    webhook_url: type === 'webhook' ? submitted.webhook_url : '',
    webhook_secret:
      type === 'webhook'
        ? submitted.webhook_secret || saved.webhook_secret
        : '',
    bark_url: type === 'bark' ? submitted.bark_url : '',
    gotify_url: type === 'gotify' ? submitted.gotify_url : '',
    gotify_token: type === 'gotify' ? submitted.gotify_token : '',
    gotify_priority: type === 'gotify' ? submitted.gotify_priority : 5,
  }
}

/** 与后端相同的必填和范围检查；值是文案 key，由界面翻译。 */
export function validateNotificationSettings(
  settings: NotificationSettings
): NotificationErrors {
  const errors: NotificationErrors = {}
  if (!(settings.quota_warning_threshold > 0)) {
    errors.quota_warning_threshold = 'Warning threshold must be greater than 0'
  }
  const percent = settings.token_quota_warning_percent
  if (!(percent >= 0 && percent <= 100)) {
    errors.token_quota_warning_percent =
      'API key warning percentage must be between 0 and 100'
  }
  if (settings.notify_type === 'webhook' && !settings.webhook_url) {
    errors.webhook_url = 'Webhook URL cannot be empty'
  }
  if (settings.notify_type === 'bark' && !settings.bark_url) {
    errors.bark_url = 'Bark push URL cannot be empty'
  }
  if (settings.notify_type === 'gotify') {
    if (!settings.gotify_url) {
      errors.gotify_url = 'Gotify server URL cannot be empty'
    }
    if (!settings.gotify_token) {
      errors.gotify_token = 'Gotify token cannot be empty'
    }
  }
  return errors
}
