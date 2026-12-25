import { useMemo, useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'
import { EditorSheet } from '@/components/editor-sheet'
import { updateGroupMonitoringSettings } from '../api'
import { applyMonitoringToggles } from '../lib/monitoring-rules'
import type { GroupListMeta } from '../types'

// eflow: admin 用的"分组管理"drawer。让站长直接在监控页里勾选哪些分组进监
// 控、给每个分组打类别标签、调整类别在前端的渲染顺序。保存时一次 bulk PUT
// monitoring_groups / group_categories / category_order 三个字段；勾选结果经
// applyMonitoringToggles 折回规则，保留 1_* 这类前缀规则，只追加 name / !name 例外。
// 由调用方在打开时才挂载：表单只在打开那一刻取服务端值，轮询不会冲掉正在编辑的内容。
export function ManageGroupsSheet({
  meta,
  onClose,
  onSaved,
}: {
  meta: GroupListMeta
  onClose: () => void
  onSaved: () => void
}) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [initial] = useState(meta)
  const allGroups = initial.all_groups ?? []
  const [enabled, setEnabled] = useState<ReadonlySet<string>>(
    () => new Set(initial.monitored_groups)
  )
  const [categories, setCategories] = useState<Record<string, string>>(
    initial.categories
  )
  const [orderText, setOrderText] = useState(() =>
    initial.category_order.join('\n')
  )
  const [saving, setSaving] = useState(false)

  // 已有类别集合（从 categories map 推），datalist 自动补全用。
  const knownCategories = useMemo(() => {
    const names = [...Object.values(categories), ...initial.category_order]
      .map((name) => name.trim())
      .filter(Boolean)
    return [...new Set(names)].sort((a, b) => a.localeCompare(b))
  }, [categories, initial.category_order])

  const enabledCount = allGroups.filter((group) => enabled.has(group)).length

  const onSave = async () => {
    setSaving(true)
    try {
      const monitoring_groups = applyMonitoringToggles(
        initial.monitoring_rules ?? initial.monitored_groups ?? [],
        allGroups,
        enabled
      )
      // 删空 category 字符串避免脏数据落库。
      const group_categories: Record<string, string> = {}
      for (const [group, category] of Object.entries(categories)) {
        const value = category.trim()
        if (value) group_categories[group] = value
      }
      const category_order = orderText
        .split('\n')
        .map((name) => name.trim())
        .filter(Boolean)
      await updateGroupMonitoringSettings({
        monitoring_groups,
        group_categories,
        category_order,
      })
      await queryClient.invalidateQueries({ queryKey: ['status'] })
      toast.success(t('Saved'))
      onSaved()
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('Save failed'))
    } finally {
      setSaving(false)
    }
  }

  return (
    <EditorSheet
      open
      onOpenChange={(open) => {
        if (!open && !saving) onClose()
      }}
      title={t('Manage monitored groups')}
      description={t(
        'Pick which groups appear on the monitoring page, and tag each group with a category to fold related groups together.'
      )}
      footer={
        <>
          <Button
            type='button'
            variant='outline'
            onClick={onClose}
            disabled={saving}
          >
            {t('Cancel')}
          </Button>
          <Button type='button' onClick={onSave} disabled={saving}>
            {saving ? t('Saving...') : t('Save')}
          </Button>
        </>
      }
    >
      <div className='space-y-5'>
        <div>
          <div className='mb-2 text-sm font-medium'>
            {t('Groups')}
            <span className='text-muted-foreground ms-2 text-xs tabular-nums'>
              {enabledCount}/{allGroups.length}
            </span>
          </div>
          {(initial.monitoring_rules?.length ?? 0) > 0 && (
            <p className='text-muted-foreground mb-2 text-xs break-words'>
              {t(
                'Current rules: {{rules}}. Checkbox changes are saved as name / !name exceptions and keep prefix rules intact.',
                { rules: initial.monitoring_rules?.join(', ') }
              )}
            </p>
          )}
          <div className='divide-y rounded-lg border'>
            {allGroups.length === 0 ? (
              <div className='text-muted-foreground p-6 text-center text-sm'>
                {t('No groups configured')}
              </div>
            ) : (
              allGroups.map((group) => (
                <div
                  key={group}
                  className='flex flex-wrap items-center gap-x-3 gap-y-2 px-3 py-2'
                >
                  <Checkbox
                    id={`mon-${group}`}
                    checked={enabled.has(group)}
                    onCheckedChange={(checked) =>
                      setEnabled((prev) => {
                        const next = new Set(prev)
                        if (checked) next.add(group)
                        else next.delete(group)
                        return next
                      })
                    }
                  />
                  <label
                    htmlFor={`mon-${group}`}
                    className='min-w-0 flex-[1_1_10rem] cursor-pointer text-sm [overflow-wrap:anywhere]'
                  >
                    {group}
                  </label>
                  <Input
                    list='monitor-cat-suggestions'
                    placeholder={t('Category')}
                    aria-label={`${group} · ${t('Category')}`}
                    value={categories[group] ?? ''}
                    onChange={(e) =>
                      setCategories((prev) => ({
                        ...prev,
                        [group]: e.target.value,
                      }))
                    }
                    className='h-8 flex-[1_1_9rem] text-sm sm:max-w-44'
                  />
                </div>
              ))
            )}
          </div>
          <datalist id='monitor-cat-suggestions'>
            {knownCategories.map((name) => (
              <option key={name} value={name} />
            ))}
          </datalist>
        </div>
        <div>
          <label
            htmlFor='monitor-category-order'
            className='mb-2 block text-sm font-medium'
          >
            {t('Category order')}
            <span className='text-muted-foreground ms-2 text-xs font-normal'>
              {t(
                '(one per line; unlisted categories appear after, alphabetically)'
              )}
            </span>
          </label>
          <Textarea
            id='monitor-category-order'
            value={orderText}
            onChange={(e) => setOrderText(e.target.value)}
            rows={5}
            placeholder={t('e.g.\nClaude 模型\n国产模型\n图像模型')}
            className='text-sm'
          />
        </div>
      </div>
    </EditorSheet>
  )
}
