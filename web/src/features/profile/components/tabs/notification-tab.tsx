import { useId, useState } from 'react'
import { Bell, Mail, Server, Webhook, type LucideIcon } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { useAuthStore } from '@/stores/auth-store'
import { getCurrencyLabel } from '@/lib/currency'
import { parseQuotaFromDollars, quotaUnitsToEditableAmount } from '@/lib/format'
import { ROLE } from '@/lib/roles'
import { cn } from '@/lib/utils'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { RadioGroup, RadioGroupItem } from '@/components/ui/radio-group'
import { PasswordInput } from '@/components/password-input'
import { updateUserSettings } from '../../api'
import { NOTIFICATION_METHODS } from '../../constants'
import { parseUserSettings } from '../../lib'
import {
  changedSettings,
  otherMethodsWithDetails,
  readNotificationSettings,
  settingsAfterSave,
  validateNotificationSettings,
  type NotificationErrors,
  type NotificationSettings,
} from '../../lib/notification-settings'
import type { NotifyType, UserProfile, UserSettings } from '../../types'
import { LanguagePreferencesCard } from '../language-preferences-card'
import { SaveBar } from '../save-bar'
import { SettingsSection } from '../settings-section'
import { SwitchRow } from '../switch-row'

const NOTIFICATION_ICONS: Record<NotifyType, LucideIcon> = {
  email: Mail,
  webhook: Webhook,
  bark: Bell,
  gotify: Server,
}

type NotificationTabProps = {
  profile: UserProfile
  onSettingsSaved: (settings: Partial<UserSettings>) => void
}

export function NotificationTab({
  profile,
  onSettingsSaved,
}: NotificationTabProps) {
  const { t } = useTranslation()
  const isAdmin = profile.role >= ROLE.ADMIN
  const [saving, setSaving] = useState(false)
  const [showErrors, setShowErrors] = useState(false)
  // eflow: 只记改过的字段。资料重新读取或切换语言时，已保存的值更新，未保存的改动不丢。
  const [draft, setDraft] = useState<Partial<NotificationSettings>>({})

  const saved = readNotificationSettings(profile.setting)
  const settings: NotificationSettings = { ...saved, ...draft }
  const dirty = Object.keys(changedSettings(saved, draft)).length > 0
  const errors = showErrors ? validateNotificationSettings(settings) : {}
  const clearsOtherMethods =
    dirty && otherMethodsWithDetails(settings).length > 0

  const update = (patch: Partial<NotificationSettings>) =>
    setDraft((current) => ({ ...current, ...patch }))

  const discard = () => {
    setDraft({})
    setShowErrors(false)
  }

  const save = async () => {
    const invalid = Object.keys(validateNotificationSettings(settings))
    if (invalid.length > 0) {
      setShowErrors(true)
      document.getElementById(invalid[0])?.focus()
      return
    }

    setSaving(true)
    try {
      const response = await updateUserSettings(settings)
      if (!response.success) {
        toast.error(response.message || t('Failed to update settings'))
        return
      }
      const next = settingsAfterSave(saved, settings)
      // The API key list reads the warning settings from the auth store.
      const { user, setUser } = useAuthStore.getState().auth
      if (user) {
        const current =
          typeof user.setting === 'string'
            ? parseUserSettings(user.setting)
            : (user.setting ?? {})
        setUser({ ...user, setting: { ...current, ...next } })
      }
      onSettingsSaved(next)
      discard()
      toast.success(t('Settings updated successfully'))
    } catch (_error) {
      toast.error(t('Failed to update settings'))
    } finally {
      setSaving(false)
    }
  }

  return (
    <>
      <div className='grid gap-4 @5xl/content:grid-cols-2 @5xl/content:items-start'>
        <fieldset disabled={saving} className='min-w-0 space-y-4'>
          <SettingsSection
            title={t('Notification Method')}
            contentClassName='space-y-4'
          >
            <RadioGroup
              value={settings.notify_type}
              onValueChange={(value) =>
                update({ notify_type: value as NotifyType })
              }
              aria-label={t('Notification Method')}
              className='grid grid-cols-[repeat(auto-fit,minmax(7rem,1fr))] gap-2'
            >
              {NOTIFICATION_METHODS.map((method) => {
                const Icon = NOTIFICATION_ICONS[method.value]
                return (
                  <Label
                    key={method.value}
                    htmlFor={`notify-${method.value}`}
                    className={cn(
                      'has-focus-visible:ring-ring flex min-h-11 cursor-pointer items-center gap-2 rounded-md border px-3 py-2 transition-colors has-focus-visible:ring-2',
                      settings.notify_type === method.value
                        ? 'border-primary bg-primary/5'
                        : 'hover:border-foreground/40'
                    )}
                  >
                    <RadioGroupItem
                      value={method.value}
                      id={`notify-${method.value}`}
                      className='sr-only'
                    />
                    <Icon className='size-4 shrink-0' aria-hidden='true' />
                    <span className='min-w-0 break-words'>
                      {t(method.label)}
                    </span>
                  </Label>
                )
              })}
            </RadioGroup>
            <MethodFields settings={settings} errors={errors} update={update} />
            {clearsOtherMethods && (
              <p role='status' className='text-destructive text-sm'>
                {t(
                  'Only the selected method is kept. Saving clears the details entered for the others.'
                )}
              </p>
            )}
          </SettingsSection>
        </fieldset>

        <fieldset disabled={saving} className='min-w-0 space-y-4'>
          <SettingsSection
            title={t('Quota alerts')}
            contentClassName='space-y-4'
          >
            <Field
              id='quota_warning_threshold'
              label={t('Balance Warning Threshold ({{currency}})', {
                currency: getCurrencyLabel(),
              })}
              hint={t('Notify once when your balance falls below this amount')}
              error={errors.quota_warning_threshold}
            >
              {(control) => (
                <NumberInput
                  {...control}
                  min={0}
                  value={quotaUnitsToEditableAmount(
                    settings.quota_warning_threshold
                  )}
                  onValueChange={(value) =>
                    update({ quota_warning_threshold: toQuota(value) })
                  }
                />
              )}
            </Field>

            <div className='space-y-3 border-t pt-1'>
              <SwitchRow
                id='token_quota_warning'
                title={t('API Key Quota Warning')}
                description={t(
                  'Notify once when a limited API key falls below either line; topping the key back up re-arms the warning.'
                )}
                checked={!settings.token_quota_warning_disabled}
                onCheckedChange={(checked) =>
                  update({ token_quota_warning_disabled: !checked })
                }
              />
              {!settings.token_quota_warning_disabled && (
                <div className='space-y-2'>
                  <div className='grid grid-cols-[repeat(auto-fit,minmax(min(100%,13rem),1fr))] items-end gap-3'>
                    <Field
                      id='token_quota_warning_percent'
                      label={t('Below percentage of key total (%)')}
                      error={errors.token_quota_warning_percent}
                    >
                      {(control) => (
                        <NumberInput
                          {...control}
                          min={0}
                          max={100}
                          value={settings.token_quota_warning_percent}
                          onValueChange={(value) =>
                            update({ token_quota_warning_percent: value })
                          }
                        />
                      )}
                    </Field>
                    <Field
                      id='token_quota_warning_amount'
                      label={t('Below amount ({{currency}})', {
                        currency: getCurrencyLabel(),
                      })}
                    >
                      {(control) => (
                        <NumberInput
                          {...control}
                          min={0}
                          value={quotaUnitsToEditableAmount(
                            settings.token_quota_warning_amount
                          )}
                          onValueChange={(value) =>
                            update({
                              token_quota_warning_amount: toQuota(value),
                            })
                          }
                        />
                      )}
                    </Field>
                  </div>
                  <p className='text-muted-foreground text-xs'>
                    {t('Set either value to 0 to turn that condition off.')}
                  </p>
                </div>
              )}
            </div>
          </SettingsSection>
        </fieldset>

        <fieldset disabled={saving} className='min-w-0'>
          <SettingsSection
            title={t('Preferences')}
            contentClassName='divide-y py-1 sm:py-2'
          >
            {isAdmin && (
              <SwitchRow
                id='upstream_model_update_notify_enabled'
                title={t('Receive Upstream Model Update Notifications')}
                description={t(
                  'Only available for admins. When enabled, you will receive a summary notification via your selected method when the scheduled model check detects upstream model changes or check failures.'
                )}
                checked={settings.upstream_model_update_notify_enabled}
                onCheckedChange={(checked) =>
                  update({ upstream_model_update_notify_enabled: checked })
                }
              />
            )}
            <SwitchRow
              id='accept_unset_model_ratio_model'
              title={t('Accept Unpriced Models')}
              description={t('Allow using models without price configuration')}
              checked={settings.accept_unset_model_ratio_model}
              onCheckedChange={(checked) =>
                update({ accept_unset_model_ratio_model: checked })
              }
            />
            <SwitchRow
              id='record_ip_log'
              title={t('Record IP Address')}
              description={t('Log IP address for usage and error logs')}
              checked={settings.record_ip_log}
              onCheckedChange={(checked) => update({ record_ip_log: checked })}
            />
          </SettingsSection>
        </fieldset>

        <LanguagePreferencesCard
          profile={profile}
          onSaved={(language) => onSettingsSaved({ language })}
        />
      </div>

      <SaveBar
        dirty={dirty}
        saving={saving}
        onSave={() => void save()}
        onDiscard={discard}
      />
    </>
  )
}

function toQuota(amount: number): number {
  return Math.max(0, Math.round(parseQuotaFromDollars(amount)))
}

function MethodFields(props: {
  settings: NotificationSettings
  errors: NotificationErrors
  update: (patch: Partial<NotificationSettings>) => void
}) {
  const { t } = useTranslation()
  const { settings, errors, update } = props

  if (settings.notify_type === 'email') {
    return (
      <Field id='notification_email' label={t('Notification Email')}>
        {(control) => (
          <Input
            {...control}
            type='email'
            value={settings.notification_email}
            onChange={(e) => update({ notification_email: e.target.value })}
            placeholder={t('Leave empty to use account email')}
          />
        )}
      </Field>
    )
  }

  if (settings.notify_type === 'webhook') {
    return (
      <>
        <Field
          id='webhook_url'
          label={t('Webhook URL')}
          error={errors.webhook_url}
        >
          {(control) => (
            <Input
              {...control}
              type='url'
              value={settings.webhook_url}
              onChange={(e) => update({ webhook_url: e.target.value })}
              placeholder={t('https://example.com/webhook')}
            />
          )}
        </Field>
        <Field
          id='webhook_secret'
          label={t('Webhook Secret')}
          hint={t('Leave empty to keep unchanged')}
        >
          {(control) => (
            <PasswordInput
              {...control}
              autoComplete='off'
              value={settings.webhook_secret}
              onChange={(e) => update({ webhook_secret: e.target.value })}
              placeholder={t('Enter secret key')}
            />
          )}
        </Field>
      </>
    )
  }

  if (settings.notify_type === 'bark') {
    return (
      <Field
        id='bark_url'
        label={t('Bark Push URL')}
        hint={
          <>
            {t('Template variables:')} {'{{title}}'}, {'{{content}}'}
          </>
        }
        error={errors.bark_url}
      >
        {(control) => (
          <Input
            {...control}
            type='url'
            value={settings.bark_url}
            onChange={(e) => update({ bark_url: e.target.value })}
            placeholder={t('https://api.day.app/yourkey/{{title}}/{{content}}')}
          />
        )}
      </Field>
    )
  }

  return (
    <>
      <Field
        id='gotify_url'
        label={t('Gotify Server URL')}
        hint={t('Enter the full URL of your Gotify server')}
        error={errors.gotify_url}
      >
        {(control) => (
          <Input
            {...control}
            type='url'
            value={settings.gotify_url}
            onChange={(e) => update({ gotify_url: e.target.value })}
            placeholder={t('https://gotify.example.com')}
          />
        )}
      </Field>
      <Field
        id='gotify_token'
        label={t('Gotify Application Token')}
        hint={
          <>
            {t('Token obtained from your Gotify application')}{' '}
            <a
              href='https://gotify.net/'
              target='_blank'
              rel='noopener noreferrer'
              className='text-primary hover:underline'
            >
              {t('Gotify Documentation')}
            </a>
          </>
        }
        error={errors.gotify_token}
      >
        {(control) => (
          <PasswordInput
            {...control}
            autoComplete='off'
            value={settings.gotify_token}
            onChange={(e) => update({ gotify_token: e.target.value })}
            placeholder={t('Enter application token')}
          />
        )}
      </Field>
      <Field
        id='gotify_priority'
        label={t('Message Priority')}
        hint={t('Priority level from 0 (lowest) to 10 (highest), default is 5')}
      >
        {(control) => (
          <NumberInput
            {...control}
            min={0}
            max={10}
            value={settings.gotify_priority}
            onValueChange={(value) =>
              update({ gotify_priority: Math.trunc(value) })
            }
          />
        )}
      </Field>
    </>
  )
}

type FieldControl = {
  id: string
  'aria-invalid': boolean
  'aria-describedby': string
}

function Field(props: {
  id: string
  label: string
  hint?: React.ReactNode
  /** 文案 key */
  error?: string
  children: (control: FieldControl) => React.ReactNode
}) {
  const { t } = useTranslation()
  const describedBy = useId()
  return (
    <div className='min-w-0 space-y-1.5'>
      <Label htmlFor={props.id} className='leading-5'>
        {props.label}
      </Label>
      {props.children({
        id: props.id,
        'aria-invalid': !!props.error,
        'aria-describedby': describedBy,
      })}
      <div id={describedBy} className='space-y-1 text-xs empty:hidden'>
        {props.error && (
          <p role='alert' className='text-destructive'>
            {t(props.error)}
          </p>
        )}
        {props.hint != null && (
          <p className='text-muted-foreground'>{props.hint}</p>
        )}
      </div>
    </div>
  )
}

/** 输入过程中保留原文（可以清空、可以打小数点），失焦后显示实际生效的值。 */
function NumberInput({
  value,
  onValueChange,
  ...props
}: FieldControl & {
  value: number
  min?: number
  max?: number
  onValueChange: (value: number) => void
}) {
  const [text, setText] = useState<string | null>(null)
  return (
    <Input
      {...props}
      type='number'
      inputMode='decimal'
      step='any'
      value={text ?? String(value)}
      onChange={(e) => {
        setText(e.target.value)
        onValueChange(Number(e.target.value) || 0)
      }}
      onBlur={() => setText(null)}
    />
  )
}
