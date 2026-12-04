import { useState } from 'react'
import { Mail } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import { sendEnforcementTestEmail, updateEnforcementConfig } from '../../api'
import type { EnforcementConfig } from '../../types'
import { Field } from '../field'

type EnforcementConfigFormProps = {
  /** 服务端当前配置；只在挂载时读一次，之后表单自己持有编辑中的值 */
  initialConfig: EnforcementConfig
}

/** 执行配置表单 + 发送测试邮件。未在表单里出现的字段原样带回，保存时不丢 */
export function EnforcementConfigForm({
  initialConfig,
}: EnforcementConfigFormProps) {
  const { t } = useTranslation()
  const [config, setConfig] = useState(initialConfig)
  const [saving, setSaving] = useState(false)
  const [sendingTest, setSendingTest] = useState(false)

  const updateConfig = (patch: Partial<EnforcementConfig>) =>
    setConfig((previous) => ({ ...previous, ...patch }))

  const saveConfig = async () => {
    if (saving) return
    setSaving(true)
    try {
      await updateEnforcementConfig(config)
      toast.success(t('Enforcement config saved'))
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('Save failed'))
    } finally {
      setSaving(false)
    }
  }

  const sendTest = async () => {
    setSendingTest(true)
    try {
      await sendEnforcementTestEmail()
      toast.success(t('Test email sent'))
    } catch (e) {
      toast.error(
        e instanceof Error ? e.message : t('Failed to send test email')
      )
    } finally {
      setSendingTest(false)
    }
  }

  return (
    <fieldset
      disabled={saving}
      className='bg-card space-y-4 rounded-xl border p-4'
    >
      <Field label={t('Enabled')}>
        <Switch
          checked={config.enabled}
          disabled={saving}
          onCheckedChange={(enabled) => updateConfig({ enabled })}
        />
      </Field>
      <div className='grid gap-3 sm:grid-cols-2'>
        <Field label={t('Auto-disable threshold')}>
          <Input
            type='number'
            min={0}
            value={config.ban_threshold}
            onChange={(e) =>
              updateConfig({ ban_threshold: Number(e.target.value) })
            }
          />
        </Field>
        <Field label={t('Count window (hours)')}>
          <Input
            type='number'
            min={0}
            value={config.count_window_hours}
            onChange={(e) =>
              updateConfig({ count_window_hours: Number(e.target.value) })
            }
          />
        </Field>
        <Field label={t('Email on hit')}>
          <Switch
            checked={config.email_on_hit}
            disabled={saving}
            onCheckedChange={(email_on_hit) => updateConfig({ email_on_hit })}
          />
        </Field>
        <Field label={t('Email on auto-ban')}>
          <Switch
            checked={config.email_on_auto_ban}
            disabled={saving}
            onCheckedChange={(email_on_auto_ban) =>
              updateConfig({ email_on_auto_ban })
            }
          />
        </Field>
      </div>
      <div className='flex flex-wrap justify-end gap-2'>
        <Button
          type='button'
          variant='outline'
          onClick={() => void sendTest()}
          disabled={sendingTest || saving}
        >
          <Mail className='mr-1.5 h-3.5 w-3.5' />
          {t('Send test email')}
        </Button>
        <Button onClick={() => void saveConfig()} disabled={saving}>
          {t('Save configuration')}
        </Button>
      </div>
    </fieldset>
  )
}
