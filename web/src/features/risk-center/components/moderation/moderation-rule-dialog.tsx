import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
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
import { saveModerationRule } from '../../api'
import { parseModerationConditions } from '../../lib/config-contract'
import type { ModerationRule } from '../../types'
import { Field } from '../field'

type ModerationRuleDialogProps = {
  open: boolean
  onOpenChange: (open: boolean) => void
  /** 打开时要编辑的规则；id 为 0 表示新建（由调用方给出初始模板） */
  rule: ModerationRule
  onSaved: () => void
}

/** 审核规则的新建 / 编辑弹窗；条件用 JSON 数组文本编辑，保存时校验 */
export function ModerationRuleDialog({
  open,
  onOpenChange,
  rule,
  onSaved,
}: ModerationRuleDialogProps) {
  const { t } = useTranslation()
  const [form, setForm] = useState<ModerationRule>(rule)
  const [conditionsText, setConditionsText] = useState('[]')
  const [saving, setSaving] = useState(false)

  // 每次打开都从传入的规则重新开始，上一次未保存的编辑不保留
  useEffect(() => {
    if (!open) return
    setForm(rule)
    setConditionsText(JSON.stringify(rule.conditions, null, 2))
  }, [open, rule])

  const update = (patch: Partial<ModerationRule>) =>
    setForm((previous) => ({ ...previous, ...patch }))

  const handleSave = async () => {
    if (!form.name.trim()) {
      toast.error(t('Please enter a rule name'))
      return
    }
    setSaving(true)
    try {
      await saveModerationRule({
        ...form,
        conditions: parseModerationConditions(conditionsText),
      })
      toast.success(t('Rule saved'))
      onOpenChange(false)
      onSaved()
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('Save failed'))
    } finally {
      setSaving(false)
    }
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className='sm:max-w-lg'>
        <DialogHeader>
          <DialogTitle>
            {form.id > 0
              ? t('Edit moderation rule')
              : t('Create moderation rule')}
          </DialogTitle>
          <DialogDescription>
            {t('Trigger when category score crosses threshold')}
          </DialogDescription>
        </DialogHeader>
        <div className='space-y-3'>
          <Field label={t('Name')}>
            <Input
              value={form.name}
              onChange={(e) => update({ name: e.target.value })}
            />
          </Field>
          <Field label={t('Moderation conditions (JSON array)')}>
            <Textarea
              rows={8}
              value={conditionsText}
              onChange={(e) => setConditionsText(e.target.value)}
              className='font-mono text-xs'
            />
          </Field>
          <Field label={t('Groups')}>
            <Input
              value={form.groups.join(',')}
              onChange={(e) => update({ groups: e.target.value.split(',') })}
            />
          </Field>
          <Field label={t('Match mode')}>
            <Select
              value={form.match_mode}
              onValueChange={(mode) =>
                update({ match_mode: mode as ModerationRule['match_mode'] })
              }
            >
              <SelectTrigger>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectGroup>
                  <SelectItem value='all'>{t('All')}</SelectItem>
                  <SelectItem value='any'>{t('Any')}</SelectItem>
                </SelectGroup>
              </SelectContent>
            </Select>
          </Field>
          <div className='grid gap-3 sm:grid-cols-2'>
            <Field label={t('Score weight')}>
              <Input
                type='number'
                value={form.score_weight}
                onChange={(e) =>
                  update({ score_weight: Number(e.target.value) })
                }
              />
            </Field>
            <Field label={t('Priority')}>
              <Input
                type='number'
                value={form.priority ?? 50}
                onChange={(e) =>
                  update({ priority: Number(e.target.value) || 50 })
                }
              />
            </Field>
          </div>
          <Field label={t('Action')}>
            <Select
              value={form.action}
              onValueChange={(action) =>
                update({ action: action as ModerationRule['action'] })
              }
            >
              <SelectTrigger>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value='observe'>{t('Observe')}</SelectItem>
                <SelectItem value='flag'>{t('Flag')}</SelectItem>
                <SelectItem value='block'>{t('Block')}</SelectItem>
              </SelectContent>
            </Select>
          </Field>
          <Field label={t('Description')}>
            <Textarea
              rows={2}
              value={form.description ?? ''}
              onChange={(e) => update({ description: e.target.value })}
            />
          </Field>
          <div className='flex items-center justify-between rounded-lg border p-3'>
            <Label>{t('Enabled')}</Label>
            <Switch
              checked={form.enabled}
              onCheckedChange={(enabled) => update({ enabled })}
            />
          </div>
        </div>
        <DialogFooter>
          <Button
            variant='outline'
            onClick={() => onOpenChange(false)}
            disabled={saving}
          >
            {t('Cancel')}
          </Button>
          <Button onClick={() => void handleSave()} disabled={saving}>
            {t('Save')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
