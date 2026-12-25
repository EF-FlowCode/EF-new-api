import { Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Button } from '@/components/ui/button'
import { Switch } from '@/components/ui/switch'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { TableEmpty } from '@/components/data-table'
import { DecisionBadge } from '../../lib/shared'
import { metricLabel, riskScopeLabel } from '../../lib/shared-utils'
import type { RiskRule } from '../../types'

type RiskRulesTableProps = {
  rules: RiskRule[]
  onToggle: (rule: RiskRule) => void
  onEdit: (rule: RiskRule) => void
  onDelete: (rule: RiskRule) => void
}

/** 分发检测规则表：一次取全、不分页，所以不走服务端列表骨架 */
export function RiskRulesTable({
  rules,
  onToggle,
  onEdit,
  onDelete,
}: RiskRulesTableProps) {
  const { t } = useTranslation()

  return (
    <div className='overflow-x-auto rounded-md border'>
      <Table pinActions>
        <TableHeader>
          <TableRow>
            <TableHead>{t('Name')}</TableHead>
            <TableHead className='w-16'>{t('Scope')}</TableHead>
            <TableHead className='w-20'>{t('Action')}</TableHead>
            <TableHead className='w-20'>{t('Priority')}</TableHead>
            <TableHead>{t('Conditions')}</TableHead>
            <TableHead className='w-20'>{t('Enabled')}</TableHead>
            <TableHead className='w-32'>{t('Operations')}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {rules.length === 0 ? (
            <TableEmpty colSpan={7} title={t('No rules')} />
          ) : (
            rules.map((rule) => (
              <TableRow key={rule.id}>
                <TableCell className='max-w-[26rem]'>
                  <div className='truncate font-medium'>{rule.name}</div>
                  {rule.description && (
                    <div
                      className='text-muted-foreground truncate text-xs'
                      title={rule.description}
                    >
                      {rule.description}
                    </div>
                  )}
                </TableCell>
                <TableCell className='text-xs whitespace-nowrap'>
                  {t(riskScopeLabel(rule.scope))}
                </TableCell>
                <TableCell>
                  <DecisionBadge decision={rule.action} />
                </TableCell>
                <TableCell className='font-mono text-xs'>
                  {rule.priority}
                </TableCell>
                <TableCell className='text-muted-foreground text-xs'>
                  {rule.conditions
                    .map(
                      (c) => `${t(metricLabel(c.metric))} ${c.op} ${c.value}`
                    )
                    .join(' / ')}
                </TableCell>
                <TableCell>
                  <Switch
                    checked={rule.enabled}
                    onCheckedChange={() => onToggle(rule)}
                  />
                </TableCell>
                <TableCell>
                  <div className='flex gap-1'>
                    <Button
                      size='sm'
                      variant='ghost'
                      onClick={() => onEdit(rule)}
                    >
                      {t('Edit')}
                    </Button>
                    <Button
                      size='icon'
                      variant='ghost'
                      className='text-muted-foreground hover:text-destructive h-8 w-8'
                      onClick={() => onDelete(rule)}
                    >
                      <Trash2 className='h-3.5 w-3.5' />
                    </Button>
                  </div>
                </TableCell>
              </TableRow>
            ))
          )}
        </TableBody>
      </Table>
    </div>
  )
}
