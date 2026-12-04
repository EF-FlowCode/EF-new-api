import { useEffect, useId, useSyncExternalStore } from 'react'
import { unsavedRegistry } from '../utils/unsaved-changes'

/**
 * 把一个表单「有没有未保存的修改」登记到系统设置的统一登记表；
 * 表单卸载时自动撤销。离开页面前的确认由 SystemSettings 布局统一处理。
 */
export function useReportUnsavedChanges(dirty: boolean) {
  const id = useId()

  useEffect(() => {
    unsavedRegistry.set(id, dirty)
    return () => unsavedRegistry.set(id, false)
  }, [id, dirty])
}

/** 设置项保存成功的累计次数；每成功一次加一。 */
export function useSavedCount() {
  return useSyncExternalStore(
    unsavedRegistry.subscribe,
    unsavedRegistry.savedCount
  )
}

/** 当前系统设置页面上是否有任何表单存在未保存的修改。 */
export function useHasUnsavedChanges() {
  return useSyncExternalStore(
    unsavedRegistry.subscribe,
    unsavedRegistry.hasUnsaved
  )
}
