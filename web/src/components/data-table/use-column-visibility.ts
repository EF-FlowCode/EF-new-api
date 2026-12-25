import { useCallback, useState } from 'react'
import type { OnChangeFn, VisibilityState } from '@tanstack/react-table'

const PREFIX = 'eflow:columns:'

function readSaved(key?: string): VisibilityState {
  if (!key) return {}
  try {
    const parsed: unknown = JSON.parse(localStorage.getItem(PREFIX + key) ?? '')
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed))
      return {}
    return Object.fromEntries(
      Object.entries(parsed).filter(([, shown]) => typeof shown === 'boolean')
    )
  } catch {
    return {}
  }
}

/**
 * eflow: 列显隐，传 storageKey 时记在本机。initial 是默认隐藏的列；
 * 用户改过的列以用户的为准，之后新增的列仍按默认值。
 */
export function useColumnVisibility(
  storageKey?: string,
  initial: VisibilityState = {}
): [VisibilityState, OnChangeFn<VisibilityState>] {
  const [visibility, setVisibility] = useState<VisibilityState>(() => ({
    ...initial,
    ...readSaved(storageKey),
  }))

  const onChange = useCallback<OnChangeFn<VisibilityState>>(
    (updater) => {
      const next = typeof updater === 'function' ? updater(visibility) : updater
      setVisibility(next)
      if (!storageKey) return
      try {
        localStorage.setItem(PREFIX + storageKey, JSON.stringify(next))
      } catch {
        // 本机存储不可用时只在当前页面生效
      }
    },
    [storageKey, visibility]
  )

  return [visibility, onChange]
}
