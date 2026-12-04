import { useTranslation } from 'react-i18next'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'
import type { RiskRule } from '../../types'

type RiskRuleGroupsProps = {
  groupOptions: string[]
  groups: string[]
  onChange: (groups: string[]) => void
}

/** 规则弹窗里的适用分组多选；没有可选分组时整块不显示 */
export function RiskRuleGroups({
  groupOptions,
  groups,
  onChange,
}: RiskRuleGroupsProps) {
  const { t } = useTranslation()
  if (groupOptions.length === 0) return null

  return (
    <div className='space-y-1.5'>
      <Label>{t('Apply to groups')}</Label>
      <div className='flex flex-wrap gap-2 rounded-lg border p-2'>
        {groupOptions.map((g) => (
          <label
            key={g}
            className='flex cursor-pointer items-center gap-1.5 text-sm'
          >
            <Checkbox
              checked={groups.includes(g)}
              onCheckedChange={(v) =>
                onChange(v ? [...groups, g] : groups.filter((x) => x !== g))
              }
            />
            {g}
          </label>
        ))}
      </div>
      <p className='text-muted-foreground text-xs'>
        {t('If empty, the rule applies to all groups.')}
      </p>
    </div>
  )
}

type RiskRuleBehaviorProps = {
  form: RiskRule
  onChange: (patch: Partial<RiskRule>) => void
}

/** 规则弹窗里的启用 / 自动封禁 / 自动恢复开关，以及恢复方式与拦截响应 */
export function RiskRuleBehavior({ form, onChange }: RiskRuleBehaviorProps) {
  const { t } = useTranslation()

  return (
    <div className='space-y-3 rounded-lg border p-3'>
      <div className='flex items-center justify-between'>
        <Label>{t('Enabled')}</Label>
        <Switch
          checked={form.enabled}
          onCheckedChange={(v) => onChange({ enabled: v })}
        />
      </div>
      <div className='flex items-center justify-between'>
        <Label>{t('Auto block')}</Label>
        <Switch
          checked={form.auto_block}
          onCheckedChange={(v) => onChange({ auto_block: v })}
        />
      </div>
      <div className='flex items-center justify-between'>
        <Label>{t('Auto recover')}</Label>
        <Switch
          checked={form.auto_recover}
          onCheckedChange={(v) => onChange({ auto_recover: v })}
        />
      </div>
      {form.auto_recover && (
        <div className='grid gap-3 sm:grid-cols-2'>
          <div className='space-y-1.5'>
            <Label className='text-muted-foreground text-xs'>
              {t('Recover mode')}
            </Label>
            <Select
              value={form.recover_mode}
              onValueChange={(v) =>
                onChange({ recover_mode: v as RiskRule['recover_mode'] })
              }
            >
              <SelectTrigger>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value='ttl'>{t('TTL')}</SelectItem>
                <SelectItem value='manual'>{t('Manual')}</SelectItem>
              </SelectContent>
            </Select>
          </div>
          <div className='space-y-1.5'>
            <Label className='text-muted-foreground text-xs'>
              {t('Recover after (seconds)')}
            </Label>
            <Input
              type='number'
              value={form.recover_after_seconds}
              onChange={(e) =>
                onChange({
                  recover_after_seconds: Number(e.target.value) || 0,
                })
              }
            />
          </div>
        </div>
      )}
      <div className='grid gap-3 sm:grid-cols-2'>
        <div className='space-y-1.5'>
          <Label className='text-muted-foreground text-xs'>
            {t('Response status code')}
          </Label>
          <Input
            type='number'
            value={form.response_status_code}
            onChange={(e) =>
              onChange({
                response_status_code: Number(e.target.value) || 429,
              })
            }
          />
        </div>
        <div className='space-y-1.5'>
          <Label className='text-muted-foreground text-xs'>
            {t('Response message')}
          </Label>
          <Input
            value={form.response_message}
            onChange={(e) => onChange({ response_message: e.target.value })}
          />
        </div>
      </div>
    </div>
  )
}
