import { useState } from 'react'
import { Plus, RefreshCw } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { deleteRule, updateRule } from '../../api'
import type { RiskRule } from '../../types'
import { RiskRuleDialog } from './risk-rule-dialog'
import { RiskRulesTable } from './risk-rules-table'

type RiskRulesPanelProps = {
  rules: RiskRule[]
  /** 规则可选的适用分组 */
  groupOptions: string[]
  /** 重新拉取概览 + 分组 + 规则（刷新按钮与每次写操作成功后调用） */
  onReload: () => void
}

/** 分发检测 · 规则：规则表 + 新建 / 编辑弹窗 + 启停 + 删除确认 */
export function RiskRulesPanel({
  rules,
  groupOptions,
  onReload,
}: RiskRulesPanelProps) {
  const { t } = useTranslation()
  const [editorOpen, setEditorOpen] = useState(false)
  const [editingRule, setEditingRule] = useState<RiskRule | null>(null)
  const [pendingDelete, setPendingDelete] = useState<RiskRule | null>(null)
  const [deleting, setDeleting] = useState(false)

  const openEditor = (rule: RiskRule | null) => {
    setEditingRule(rule)
    setEditorOpen(true)
  }

  const handleToggleRule = async (rule: RiskRule) => {
    try {
      // 写入合同使用数组，读取时的 JSON 文本已在 API 边界解析。
      await updateRule(rule.id, { ...rule, enabled: !rule.enabled })
      toast.success(t('Rule updated'))
      onReload()
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('Save failed'))
    }
  }

  const handleDeleteRule = async (rule: RiskRule) => {
    setDeleting(true)
    try {
      await deleteRule(rule.id)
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
          {t('Total {{n}} rules ({{enabled}} enabled)', {
            n: rules.length,
            enabled: rules.filter((r) => r.enabled).length,
          })}
        </div>
        <div className='flex gap-2'>
          <Button variant='outline' size='sm' onClick={onReload}>
            <RefreshCw className='mr-1.5 h-3.5 w-3.5' />
            {t('Refresh')}
          </Button>
          <Button size='sm' onClick={() => openEditor(null)}>
            <Plus className='mr-1.5 h-3.5 w-3.5' />
            {t('Create rule')}
          </Button>
        </div>
      </div>

      <RiskRulesTable
        rules={rules}
        onToggle={(rule) => void handleToggleRule(rule)}
        onEdit={openEditor}
        onDelete={setPendingDelete}
      />

      <RiskRuleDialog
        open={editorOpen}
        onOpenChange={setEditorOpen}
        rule={editingRule}
        groupOptions={groupOptions}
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
