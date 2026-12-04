import { useState } from 'react'
import { Plus, RefreshCw } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { deleteModerationRule, saveModerationRule } from '../../api'
import type { ModerationCategory, ModerationRule } from '../../types'
import { ModerationRuleDialog } from './moderation-rule-dialog'
import { ModerationRulesTable } from './moderation-rules-table'

const EMPTY_RULE: ModerationRule = {
  id: 0,
  name: '',
  enabled: true,
  conditions: [],
  match_mode: 'all',
  score_weight: 1,
  action: 'observe',
  groups: [],
  description: '',
  priority: 50,
}

type ModerationRulesPanelProps = {
  rules: ModerationRule[]
  /** 审核分类；新建规则的默认条件取第一个，没有分类时不能新建 */
  categories: ModerationCategory[]
  /** 重新拉取概览 / 队列 / 分类 / 规则（刷新按钮与每次写操作成功后调用） */
  onReload: () => void
}

/** 内容审核 · 规则：规则表 + 新建 / 编辑弹窗 + 启停 + 删除确认 */
export function ModerationRulesPanel({
  rules,
  categories,
  onReload,
}: ModerationRulesPanelProps) {
  const { t } = useTranslation()
  const [editorOpen, setEditorOpen] = useState(false)
  const [editingRule, setEditingRule] = useState<ModerationRule>(EMPTY_RULE)
  const [pendingDelete, setPendingDelete] = useState<ModerationRule | null>(
    null
  )
  const [deleting, setDeleting] = useState(false)

  const openEditor = (rule: ModerationRule) => {
    setEditingRule(rule)
    setEditorOpen(true)
  }

  const openCreate = () =>
    openEditor({
      ...EMPTY_RULE,
      conditions: [
        { category: categories[0]?.name || '', op: '>=', value: 0.5 },
      ],
    })

  const handleToggleRule = async (rule: ModerationRule, enabled: boolean) => {
    try {
      await saveModerationRule({ ...rule, enabled })
      onReload()
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('Save failed'))
    }
  }

  const handleDeleteRule = async (rule: ModerationRule) => {
    setDeleting(true)
    try {
      await deleteModerationRule(rule.id)
      toast.success(t('Deleted'))
      onReload()
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('Delete failed'))
    } finally {
      setDeleting(false)
      setPendingDelete(null)
    }
  }

  return (
    <div className='space-y-3'>
      <div className='flex flex-wrap items-center justify-between gap-2'>
        <div className='text-muted-foreground text-sm'>
          {t('Total {{n}} rules', { n: rules.length })}
        </div>
        <div className='flex gap-2'>
          <Button variant='outline' size='sm' onClick={onReload}>
            <RefreshCw className='mr-1.5 h-3.5 w-3.5' />
            {t('Refresh')}
          </Button>
          <Button
            size='sm'
            onClick={openCreate}
            disabled={categories.length === 0}
          >
            <Plus className='mr-1.5 h-3.5 w-3.5' />
            {t('Create rule')}
          </Button>
        </div>
      </div>

      <ModerationRulesTable
        rules={rules}
        onToggle={(rule, enabled) => void handleToggleRule(rule, enabled)}
        onEdit={openEditor}
        onDelete={setPendingDelete}
      />

      <ModerationRuleDialog
        open={editorOpen}
        onOpenChange={setEditorOpen}
        rule={editingRule}
        onSaved={onReload}
      />

      <ConfirmDialog
        open={pendingDelete !== null}
        onOpenChange={(open) => {
          if (!open && !deleting) setPendingDelete(null)
        }}
        title={t('Delete this rule?')}
        desc={`${pendingDelete?.name ?? ''}. ${t('This action cannot be undone.')}`}
        confirmText={t('Delete')}
        destructive
        isLoading={deleting}
        handleConfirm={() => {
          if (pendingDelete) void handleDeleteRule(pendingDelete)
        }}
      />
    </div>
  )
}
