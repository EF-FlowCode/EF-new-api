import { Plus, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { metricOptionsForScope, RISK_OP_OPTIONS } from '../../lib/shared-utils'
import type { RiskCondition, RiskRule } from '../../types'

type RiskRuleConditionsProps = {
  /** 当前作用域决定可选指标 */
  scope: RiskRule['scope']
  conditions: RiskCondition[]
  onAdd: () => void
  onUpdate: (index: number, patch: Partial<RiskCondition>) => void
  onRemove: (index: number) => void
}

/** 规则弹窗里的条件编辑区：指标 / 比较符 / 阈值，可增删 */
export function RiskRuleConditions({
  scope,
  conditions,
  onAdd,
  onUpdate,
  onRemove,
}: RiskRuleConditionsProps) {
  const { t } = useTranslation()
  const metricOpts = metricOptionsForScope(scope)

  return (
    <div className='space-y-2'>
      <div className='flex items-center justify-between'>
        <Label>{t('Conditions')}</Label>
        <Button type='button' size='sm' variant='outline' onClick={onAdd}>
          <Plus className='mr-1.5 h-3.5 w-3.5' />
          {t('Add condition')}
        </Button>
      </div>
      {conditions.map((c, i) => (
        <div
          key={i}
          className='bg-muted/40 flex flex-wrap items-end gap-2 rounded-lg border p-2'
        >
          <div className='min-w-[150px] flex-1'>
            <Label className='text-muted-foreground text-xs'>
              {t('Metric')}
            </Label>
            <Select
              value={c.metric}
              onValueChange={(v) => onUpdate(i, { metric: v })}
            >
              <SelectTrigger>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {metricOpts.map((o) => (
                  <SelectItem key={o.value} value={o.value}>
                    {t(o.label)}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
          <div className='w-24'>
            <Label className='text-muted-foreground text-xs'>{t('Op')}</Label>
            <Select value={c.op} onValueChange={(v) => onUpdate(i, { op: v })}>
              <SelectTrigger>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {RISK_OP_OPTIONS.map((op) => (
                  <SelectItem key={op} value={op}>
                    {op}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
          <div className='w-28'>
            <Label className='text-muted-foreground text-xs'>
              {t('Value')}
            </Label>
            <Input
              type='number'
              value={c.value}
              onChange={(e) =>
                onUpdate(i, { value: Number(e.target.value) || 0 })
              }
            />
          </div>
          <Button
            type='button'
            variant='ghost'
            size='icon'
            onClick={() => onRemove(i)}
            className='text-muted-foreground hover:text-destructive'
          >
            <Trash2 className='h-4 w-4' />
          </Button>
        </div>
      ))}
    </div>
  )
}
