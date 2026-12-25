import { SettingsSaveBar } from '@/features/admin/components/settings-save-bar'
import type { ComponentProps } from 'react'
import type { Button } from '@/components/ui/button'

// eflow: 管理后台重设计后，配置的保存入口统一为
// 吸底的 SettingsSaveBar：只在有改动时出现，写明改了几项，带「放弃更改」「保存」。
// 这个组件保留原名与参数，供各配置分区原地切换：
//   - 在 react-hook-form 的 <Form> 里不传 dirty：自动对比、submit 提交；
//   - 状态不在表单里的传 dirty（与 onClick 保存）。
// untracked 已废弃：判断不了改动的分区必须自己传 dirty。为了兼容尚未改完的调用点，
// 传 untracked 时按「始终可保存」处理（保存栏常驻，但不登记离开提醒）。

type ButtonProps = Omit<ComponentProps<typeof Button>, 'children' | 'type'>

type SettingsSaveButtonProps = ButtonProps & {
  isSaving?: boolean
  type?: 'submit' | 'button'
  dirty?: boolean
  /** @deprecated 传 dirty。 */
  untracked?: boolean
  hideMark?: boolean
  /** 放弃更改：不传时表单内回到已保存值；表单外不显示该按钮 */
  onDiscard?: () => void
  changedCount?: number
}

export function SettingsSaveButton({
  isSaving = false,
  type = 'submit',
  dirty,
  untracked = false,
  onClick,
  onDiscard,
  changedCount,
}: SettingsSaveButtonProps) {
  const onSave = onClick ? () => onClick(undefined as never) : undefined
  if (untracked) {
    return (
      <SettingsSaveBar
        dirty
        isSaving={isSaving}
        onSave={onSave}
        onDiscard={onDiscard}
        changedCount={changedCount}
        untracked
      />
    )
  }
  if (dirty !== undefined || type === 'button') {
    return (
      <SettingsSaveBar
        dirty={dirty ?? true}
        isSaving={isSaving}
        onSave={onSave}
        onDiscard={onDiscard}
        changedCount={changedCount}
      />
    )
  }
  return <SettingsSaveBar isSaving={isSaving} onDiscard={onDiscard} />
}
