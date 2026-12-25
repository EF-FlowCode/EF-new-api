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
import type { ModerationRule } from '../../types'

type ModerationRulesTableProps = {
  rules: ModerationRule[]
  onToggle: (rule: ModerationRule, enabled: boolean) => void
  onEdit: (rule: ModerationRule) => void
  onDelete: (rule: ModerationRule) => void
}

/** 审核规则表：一次取全、不分页，所以不走服务端列表骨架 */
export function ModerationRulesTable({
  rules,
  onToggle,
  onEdit,
  onDelete,
}: ModerationRulesTableProps) {
  const { t } = useTranslation()

  return (
    <div className='overflow-x-auto rounded-md border'>
      <Table pinActions>
        <TableHeader>
          <TableRow>
            <TableHead>{t('Name')}</TableHead>
            <TableHead>{t('Category')}</TableHead>
            <TableHead className='w-24'>{t('Match mode')}</TableHead>
            <TableHead className='w-20'>{t('Action')}</TableHead>
            <TableHead className='w-20'>{t('Enabled')}</TableHead>
            <TableHead className='w-32'>{t('Operations')}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {rules.length === 0 ? (
            <TableEmpty colSpan={6} title={t('No rules')} />
          ) : (
            rules.map((rule) => (
              <TableRow key={rule.id}>
                <TableCell>
                  <div className='font-medium'>{rule.name}</div>
                  {rule.description && (
                    <div className='text-muted-foreground line-clamp-1 text-xs'>
                      {rule.description}
                    </div>
                  )}
                </TableCell>
                <TableCell className='font-mono text-xs'>
                  {rule.conditions
                    .map(
                      (condition) =>
                        `${condition.category} ${condition.op} ${condition.value}`
                    )
                    .join('; ')}
                </TableCell>
                <TableCell className='font-mono text-xs'>
                  {rule.match_mode}
                </TableCell>
                <TableCell>
                  <DecisionBadge decision={rule.action} />
                </TableCell>
                <TableCell>
                  <Switch
                    checked={rule.enabled}
                    onCheckedChange={(enabled) => onToggle(rule, enabled)}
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
