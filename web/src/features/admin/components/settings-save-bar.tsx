import { useState, type ReactNode } from 'react'
import { useFormContext, useWatch } from 'react-hook-form'
import { Loader2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import {
  useReportUnsavedChanges,
  useSavedCount,
} from '@/features/system-settings/hooks/use-unsaved-changes'
import {
  hasUnsavedChanges,
  isDirtyAgainstSaved,
} from '@/features/system-settings/utils/unsaved-changes'
import { flattenValues } from '@/features/system-settings/utils/dot-path-values'

// eflow: 管理端配置唯一的保存入口。
// 吸底条，只在有改动时出现，写明改了几项，带「放弃更改」「保存」；
// 改动登记到 unsavedRegistry，切标签 / 关页前提醒。没有 untracked 模式。

type BarViewProps = {
  dirty: boolean
  changedCount?: number
  isSaving: boolean
  onSave?: () => void
  onDiscard?: () => void
  /** 保存按钮 type：在 form 里用 submit */
  submit?: boolean
  extra?: ReactNode
  /** 兼容旧的 untracked 调用点：常驻但不登记离开提醒 */
  untracked?: boolean
}

function BarView({
  dirty,
  changedCount,
  isSaving,
  onSave,
  onDiscard,
  submit,
  extra,
  untracked,
}: BarViewProps) {
  const { t } = useTranslation()
  useReportUnsavedChanges(dirty && !untracked)
  if (!dirty && !isSaving) return null
  return (
    <div
      role='region'
      aria-label={t('Unsaved changes')}
      className={cn(
        'bg-background/95 border-primary/40 sticky bottom-0 z-20 mt-4 flex flex-wrap items-center gap-2 rounded-lg border px-3 py-2 shadow-md backdrop-blur'
      )}
    >
      <span className='bg-primary size-2 shrink-0 rounded-full' aria-hidden />
      <span className='text-sm'>
        {untracked
          ? t('Save changes in this section')
          : changedCount && changedCount > 0
            ? t('{{count}} unsaved changes', { count: changedCount })
            : t('Unsaved changes')}
      </span>
      {extra}
      <div className='ms-auto flex items-center gap-2'>
        {onDiscard && (
          <Button
            type='button'
            variant='ghost'
            size='sm'
            disabled={isSaving}
            onClick={onDiscard}
          >
            {t('Discard changes')}
          </Button>
        )}
        <Button
          type={submit ? 'submit' : 'button'}
          size='sm'
          disabled={isSaving}
          onClick={submit ? undefined : onSave}
          aria-busy={isSaving}
        >
          {isSaving && <Loader2 className='size-4 animate-spin' />}
          {isSaving ? t('Saving...') : t('Save')}
        </Button>
      </div>
    </div>
  )
}

function countChanged(values: unknown, saved: unknown): number {
  const current = flattenValues((values ?? {}) as Record<string, unknown>)
  const baseline = flattenValues((saved ?? {}) as Record<string, unknown>)
  const keys = new Set([...Object.keys(current), ...Object.keys(baseline)])
  let n = 0
  for (const key of keys) {
    if (hasUnsavedChanges({ v: current[key] }, { v: baseline[key] })) n += 1
  }
  return n
}

function FormSaveBar({
  isSaving,
  onDiscard,
  extra,
}: {
  isSaving: boolean
  onDiscard?: () => void
  extra?: ReactNode
}) {
  const { control, reset } = useFormContext()
  const values = useWatch({ control })
  const savedCount = useSavedCount()
  const [track, setTrack] = useState({
    wasSaving: false,
    countAtStart: savedCount,
    lastSaved: undefined as unknown,
  })
  if (isSaving !== track.wasSaving) {
    setTrack({
      wasSaving: isSaving,
      countAtStart: isSaving ? savedCount : track.countAtStart,
      lastSaved:
        !isSaving && savedCount !== track.countAtStart ? values : track.lastSaved,
    })
  }
  const baseline = track.lastSaved ?? control._defaultValues
  const dirty = isDirtyAgainstSaved(values, control._defaultValues, track.lastSaved)
  return (
    <BarView
      dirty={dirty}
      changedCount={dirty ? countChanged(values, baseline) : 0}
      isSaving={isSaving}
      submit
      onDiscard={onDiscard ?? (() => reset(baseline as Record<string, unknown>))}
      extra={extra}
    />
  )
}

type SettingsSaveBarProps = {
  isSaving?: boolean
  /** 不在 react-hook-form 里：自己传是否有改动、改了几项、保存与放弃 */
  dirty?: boolean
  changedCount?: number
  onSave?: () => void
  onDiscard?: () => void
  extra?: ReactNode
  /** @deprecated 仅兼容旧调用点 */
  untracked?: boolean
}

/**
 * 放在配置表单末尾。在 react-hook-form 的 <Form> 里不传 dirty：自动对比已保存值、
 * 计算改动项数，「放弃更改」回到已保存值，「保存」提交表单。状态不在表单里的配置
 * 传 dirty / onSave / onDiscard。
 */
export function SettingsSaveBar({
  isSaving = false,
  dirty,
  changedCount,
  onSave,
  onDiscard,
  extra,
  untracked,
}: SettingsSaveBarProps) {
  if (dirty === undefined) {
    return <FormSaveBar isSaving={isSaving} onDiscard={onDiscard} extra={extra} />
  }
  return (
    <BarView
      dirty={dirty}
      changedCount={changedCount}
      isSaving={isSaving}
      onSave={onSave}
      onDiscard={onDiscard}
      extra={extra}
      untracked={untracked}
    />
  )
}
