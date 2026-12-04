import { useState, type ComponentProps } from 'react'
import { useFormContext, useWatch } from 'react-hook-form'
import { Loader2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Button } from '@/components/ui/button'
import {
  useReportUnsavedChanges,
  useSavedCount,
} from '../hooks/use-unsaved-changes'
import { isDirtyAgainstSaved } from '../utils/unsaved-changes'
import { UnsavedChangesMark } from './unsaved-changes-mark'

type ButtonProps = Omit<ComponentProps<typeof Button>, 'children' | 'type'>

type SettingsSaveButtonProps = ButtonProps & {
  /** 保存请求进行中：显示加载态并禁用。 */
  isSaving?: boolean
  /** 默认 submit（放在 form 里）；自己绑 onClick 保存的传 button。 */
  type?: 'submit' | 'button'
  /**
   * 是否有未保存的修改。不传时从外层 react-hook-form 的 <Form> 里自动算
   * （当前值对比已保存的默认值）；状态不在表单里的 section 自己传。
   */
  dirty?: boolean
  /** 这个 section 判断不了有没有改动：按钮不因「无改动」禁用，也不显示标记。 */
  untracked?: boolean
  /** section 自己已经有未保存提示时，不再在按钮旁重复显示。 */
  hideMark?: boolean
}

type SaveButtonViewProps = ButtonProps & {
  isSaving: boolean
  type: 'submit' | 'button'
  dirty: boolean
  tracked: boolean
  hideMark?: boolean
}

function SaveButtonView({
  isSaving,
  dirty,
  tracked,
  hideMark,
  disabled,
  ...buttonProps
}: SaveButtonViewProps) {
  const { t } = useTranslation()
  useReportUnsavedChanges(tracked && dirty)

  return (
    <div className='flex flex-wrap items-center gap-3'>
      <Button
        {...buttonProps}
        disabled={disabled || isSaving || (tracked && !dirty)}
        aria-busy={isSaving}
      >
        {isSaving && <Loader2 className='size-4 animate-spin' />}
        {isSaving ? t('Saving...') : t('Save Changes')}
      </Button>
      {tracked && !hideMark && <UnsavedChangesMark dirty={dirty} />}
    </div>
  )
}

function FormSaveButton({
  isSaving,
  ...viewProps
}: Omit<SaveButtonViewProps, 'dirty' | 'tracked'>) {
  const { control } = useFormContext()
  // 值变化和 reset（保存成功后默认值更新）都会让 useWatch 重新渲染，届时重新比较。
  const values = useWatch({ control })
  const savedCount = useSavedCount()

  // 本次保存期间成功计数涨了，说明保存成功：把此刻的表单值记为已保存。
  // 密钥类设置项后端不回传，默认值不会随保存更新，只能靠这个判断。
  const [saveTrack, setSaveTrack] = useState<{
    wasSaving: boolean
    countAtStart: number
    lastSaved: unknown
  }>({ wasSaving: false, countAtStart: savedCount, lastSaved: undefined })
  if (isSaving !== saveTrack.wasSaving) {
    setSaveTrack({
      wasSaving: isSaving,
      countAtStart: isSaving ? savedCount : saveTrack.countAtStart,
      lastSaved:
        !isSaving && savedCount !== saveTrack.countAtStart
          ? values
          : saveTrack.lastSaved,
    })
  }

  const dirty = isDirtyAgainstSaved(
    values,
    control._defaultValues,
    saveTrack.lastSaved
  )

  return (
    <SaveButtonView {...viewProps} isSaving={isSaving} dirty={dirty} tracked />
  )
}

/**
 * 系统设置统一的保存按钮：文案固定为「保存更改」，保存中显示加载态并禁用，
 * 没有改动时禁用；有改动时在旁边显示未保存标记，并登记到离开确认。
 */
export function SettingsSaveButton({
  isSaving = false,
  type = 'submit',
  dirty,
  untracked = false,
  ...viewProps
}: SettingsSaveButtonProps) {
  if (untracked) {
    return (
      <SaveButtonView
        {...viewProps}
        type={type}
        isSaving={isSaving}
        dirty={false}
        tracked={false}
      />
    )
  }

  if (dirty !== undefined) {
    return (
      <SaveButtonView
        {...viewProps}
        type={type}
        isSaving={isSaving}
        dirty={dirty}
        tracked
      />
    )
  }

  return <FormSaveButton {...viewProps} type={type} isSaving={isSaving} />
}
