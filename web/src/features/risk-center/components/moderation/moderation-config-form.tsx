import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import { updateModerationConfig } from '../../api'
import { parseModerationKeys } from '../../lib/config-contract'
import type { ModerationConfig } from '../../types'
import { Field } from '../field'

type ModerationConfigFormProps = {
  /** 服务端当前配置；只在挂载时读一次，之后表单自己持有编辑中的值 */
  initialConfig: ModerationConfig
}

/** 内容审核配置表单。未在表单里出现的字段原样带回，保存时不丢 */
export function ModerationConfigForm({
  initialConfig,
}: ModerationConfigFormProps) {
  const { t } = useTranslation()
  const [config, setConfig] = useState(initialConfig)
  const [keysText, setKeysText] = useState(() =>
    JSON.stringify(initialConfig.api_keys, null, 2)
  )
  const [saving, setSaving] = useState(false)

  const updateConfig = (patch: Partial<ModerationConfig>) => {
    setConfig((previous) => ({ ...previous, ...patch }))
  }

  const saveConfig = async () => {
    if (saving) return
    let keys: string[]
    try {
      keys = parseModerationKeys(keysText)
    } catch {
      toast.error(t('Invalid JSON'))
      return
    }
    setSaving(true)
    try {
      await updateModerationConfig({ ...config, api_keys: keys })
      toast.success(t('Moderation config saved'))
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('Save failed'))
    } finally {
      setSaving(false)
    }
  }

  return (
    <div className='flex flex-col gap-4 rounded-xl border p-4'>
      <Field label={t('Enabled')}>
        <Switch
          checked={config.enabled}
          onCheckedChange={(enabled) => updateConfig({ enabled })}
          disabled={saving}
        />
      </Field>
      <div className='grid gap-3 sm:grid-cols-2'>
        <Field label={t('Endpoint')}>
          <Input
            value={config.base_url}
            onChange={(e) => updateConfig({ base_url: e.target.value })}
            disabled={saving}
          />
        </Field>
        <Field label={t('Model')}>
          <Input
            value={config.model}
            onChange={(e) => updateConfig({ model: e.target.value })}
            disabled={saving}
          />
        </Field>
        <Field label={t('Mode')}>
          <Select
            value={config.mode}
            onValueChange={(mode) =>
              updateConfig({ mode: mode as ModerationConfig['mode'] })
            }
            disabled={saving}
          >
            <SelectTrigger>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectGroup>
                <SelectItem value='off'>{t('Disabled')}</SelectItem>
                <SelectItem value='observe_only'>{t('Observe')}</SelectItem>
                <SelectItem value='enforce'>
                  {t('Enforce moderation')}
                </SelectItem>
              </SelectGroup>
            </SelectContent>
          </Select>
        </Field>
        <Field label={t('Request timeout (ms)')}>
          <Input
            type='number'
            value={config.http_timeout_ms}
            onChange={(e) =>
              updateConfig({ http_timeout_ms: Number(e.target.value) })
            }
            disabled={saving}
          />
        </Field>
        <Field label={t('Max concurrent')}>
          <Input
            type='number'
            value={config.worker_count}
            onChange={(e) =>
              updateConfig({ worker_count: Number(e.target.value) })
            }
            disabled={saving}
          />
        </Field>
        <Field
          label={t('Moderation API keys (JSON array)')}
          className='sm:col-span-2'
        >
          <Textarea
            rows={4}
            value={keysText}
            onChange={(e) => setKeysText(e.target.value)}
            className='font-mono text-xs'
            disabled={saving}
          />
        </Field>
      </div>
      <div className='flex justify-end'>
        <Button onClick={() => void saveConfig()} disabled={saving}>
          {t('Save configuration')}
        </Button>
      </div>
    </div>
  )
}
