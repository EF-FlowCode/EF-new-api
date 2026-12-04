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
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Textarea } from '@/components/ui/textarea'
import { createRule, updateRule } from '../../api'
import { metricOptionsForScope } from '../../lib/shared-utils'
import type { RiskCondition, RiskRule } from '../../types'
import { RiskRuleConditions } from './risk-rule-conditions'
import { RiskRuleBehavior, RiskRuleGroups } from './risk-rule-options'

const EMPTY_RULE: RiskRule = {
  id: 0,
  name: '',
  description: '',
  enabled: false,
  scope: 'token',
  detector: 'distribution',
  match_mode: 'all',
  priority: 50,
  action: 'observe',
  auto_block: false,
  auto_recover: true,
  recover_mode: 'ttl',
  recover_after_seconds: 900,
  response_status_code: 429,
  response_message: '',
  score_weight: 20,
  conditions: [{ metric: 'distinct_ip_10m', op: '>=', value: 3 }],
  groups: [],
}

type Props = {
  open: boolean
  onOpenChange: (open: boolean) => void
  rule: RiskRule | null
  groupOptions: string[]
  onSaved: () => void
}

export function RiskRuleDialog({
  open,
  onOpenChange,
  rule,
  groupOptions,
  onSaved,
}: Props) {
  const { t } = useTranslation()
  const isEdit = rule !== null && rule.id > 0
  const [form, setForm] = useState<RiskRule>(EMPTY_RULE)
  const [submitting, setSubmitting] = useState(false)

  useEffect(() => {
    if (open) {
      setForm(rule ? { ...EMPTY_RULE, ...rule } : EMPTY_RULE)
    }
  }, [open, rule])

  const update = (patch: Partial<RiskRule>) =>
    setForm((prev) => ({ ...prev, ...patch }))

  const updateCondition = (idx: number, patch: Partial<RiskCondition>) => {
    setForm((prev) => ({
      ...prev,
      conditions: prev.conditions.map((c, i) =>
        i === idx ? { ...c, ...patch } : c
      ),
    }))
  }

  const removeCondition = (idx: number) => {
    setForm((prev) => ({
      ...prev,
      conditions: prev.conditions.filter((_, i) => i !== idx),
    }))
  }

  const addCondition = () => {
    const opts = metricOptionsForScope(form.scope)
    setForm((prev) => ({
      ...prev,
      conditions: [
        ...prev.conditions,
        { metric: opts[0]?.value || 'distinct_ip_10m', op: '>=', value: 1 },
      ],
    }))
  }

  const handleScope = (next: RiskRule['scope']) => {
    const opts = metricOptionsForScope(next)
    const allowed = new Set(opts.map((o) => o.value))
    setForm((prev) => ({
      ...prev,
      scope: next,
      conditions: prev.conditions.map((c) =>
        allowed.has(c.metric) ? c : { ...c, metric: opts[0]?.value || c.metric }
      ),
    }))
  }

  const submit = async () => {
    if (!form.name.trim()) {
      toast.error(t('Please enter a rule name'))
      return
    }
    if (form.conditions.length === 0) {
      toast.error(t('Add at least one condition'))
      return
    }
    setSubmitting(true)
    try {
      const payload = form
      if (isEdit) {
        await updateRule(form.id, payload)
        toast.success(t('Rule updated'))
      } else {
        await createRule(payload)
        toast.success(t('Rule created'))
      }
      onSaved()
      onOpenChange(false)
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('Save failed'))
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className='sm:max-w-2xl'>
        <DialogHeader>
          <DialogTitle>
            {isEdit ? t('Edit risk rule') : t('Create risk rule')}
          </DialogTitle>
          <DialogDescription>
            {t(
              'Rules trigger a decision when all (or any) conditions match for the configured scope.'
            )}
          </DialogDescription>
        </DialogHeader>

        <div className='max-h-[65vh] space-y-4 overflow-y-auto pr-1'>
          <div className='grid gap-3 sm:grid-cols-2'>
            <div className='space-y-1.5'>
              <Label>{t('Rule name')}</Label>
              <Input
                value={form.name}
                onChange={(e) => update({ name: e.target.value })}
                maxLength={120}
              />
            </div>
            <div className='space-y-1.5'>
              <Label>{t('Priority')}</Label>
              <Input
                type='number'
                value={form.priority}
                onChange={(e) =>
                  update({ priority: Number(e.target.value) || 0 })
                }
              />
            </div>
            <div className='space-y-1.5 sm:col-span-2'>
              <Label>{t('Description')}</Label>
              <Textarea
                value={form.description}
                onChange={(e) => update({ description: e.target.value })}
                rows={2}
              />
            </div>
            <div className='space-y-1.5'>
              <Label>{t('Scope')}</Label>
              <Select
                value={form.scope}
                onValueChange={(v) => handleScope(v as RiskRule['scope'])}
              >
                <SelectTrigger>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value='token'>{t('API key')}</SelectItem>
                  <SelectItem value='user'>{t('User')}</SelectItem>
                </SelectContent>
              </Select>
            </div>
            <div className='space-y-1.5'>
              <Label>{t('Match mode')}</Label>
              <Select
                value={form.match_mode}
                onValueChange={(v) =>
                  update({ match_mode: v as RiskRule['match_mode'] })
                }
              >
                <SelectTrigger>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value='all'>{t('Match all')}</SelectItem>
                  <SelectItem value='any'>{t('Match any')}</SelectItem>
                </SelectContent>
              </Select>
            </div>
            <div className='space-y-1.5'>
              <Label>{t('Action')}</Label>
              <Select
                value={form.action}
                onValueChange={(v) =>
                  update({ action: v as RiskRule['action'] })
                }
              >
                <SelectTrigger>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value='observe'>{t('Observe')}</SelectItem>
                  <SelectItem value='block'>{t('Block')}</SelectItem>
                </SelectContent>
              </Select>
            </div>
            <div className='space-y-1.5'>
              <Label>{t('Score weight')}</Label>
              <Input
                type='number'
                value={form.score_weight}
                onChange={(e) =>
                  update({ score_weight: Number(e.target.value) || 0 })
                }
              />
            </div>
          </div>

          <RiskRuleConditions
            scope={form.scope}
            conditions={form.conditions}
            onAdd={addCondition}
            onUpdate={updateCondition}
            onRemove={removeCondition}
          />

          <RiskRuleGroups
            groupOptions={groupOptions}
            groups={form.groups}
            onChange={(groups) => update({ groups })}
          />

          <RiskRuleBehavior form={form} onChange={update} />
        </div>

        <DialogFooter>
          <Button
            variant='outline'
            onClick={() => onOpenChange(false)}
            disabled={submitting}
          >
            {t('Cancel')}
          </Button>
          <Button onClick={submit} disabled={submitting}>
            {t('Submit')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
