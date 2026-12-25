import { useCallback, useState } from 'react'

type UseUnsavedEditGuardOptions = {
  // 正在编辑某条消息
  isEditing: boolean
  // 编辑器里的文字与原文不同
  hasUnsavedChanges: boolean
  // 关闭编辑器（丢弃未保存的改动）
  closeEditor: () => void
}

/**
 * Guards actions that would close the message editor (switching or creating
 * a conversation, clearing, trimming, deleting the active conversation).
 * With unsaved edits the action waits for the same Leave / Stay confirmation
 * the editor uses; otherwise the editor is closed and the action runs at once.
 */
export function useUnsavedEditGuard({
  isEditing,
  hasUnsavedChanges,
  closeEditor,
}: UseUnsavedEditGuardOptions) {
  const [pendingAction, setPendingAction] = useState<(() => void) | null>(null)

  const runGuarded = useCallback(
    (action: () => void) => {
      if (isEditing && hasUnsavedChanges) {
        setPendingAction(() => action)
        return
      }
      if (isEditing) closeEditor()
      action()
    },
    [isEditing, hasUnsavedChanges, closeEditor]
  )

  const confirmLeave = useCallback(() => {
    const action = pendingAction
    setPendingAction(null)
    closeEditor()
    action?.()
  }, [pendingAction, closeEditor])

  const stay = useCallback(() => setPendingAction(null), [])

  return {
    runGuarded,
    isConfirmOpen: pendingAction !== null,
    confirmLeave,
    stay,
  }
}
