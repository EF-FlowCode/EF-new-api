import { useEffect, useRef, useState } from 'react'
import type { NavigateFn } from '@/hooks/use-table-url-state'
import {
  getTicketListRestorePatch,
  hasTicketListSearchParams,
  parseTicketListPrefs,
  ticketListPrefsFromSearch,
  ticketListPrefsKey,
} from '../lib/ticket-list-view'

type UseTicketListViewMemoryOptions = {
  /** 用户端与管理端各记各的 */
  admin: boolean
  /** 路由的 search 与 navigate */
  search: Record<string, unknown>
  navigate: NavigateFn
}

function readStoredPrefs(key: string) {
  if (typeof window === 'undefined') return null
  try {
    return parseTicketListPrefs(window.localStorage.getItem(key))
  } catch {
    return null
  }
}

/**
 * eflow: 工单列表「记住上次视图」。列表状态以 URL 为准；
 * 筛选 / 排序 / 每页条数一变就往 localStorage 记一份，
 * 进入页面且 URL 里没有任何列表参数时，把上次视图一次性写进 URL（replace，不留历史记录）。
 * 筛选里包括管理端的范围视图；页码、公司名称搜索和关键字搜索不记。
 */
export function useTicketListViewMemory(
  options: UseTicketListViewMemoryOptions
): void {
  const { admin, search, navigate } = options
  const storageKey = ticketListPrefsKey(admin)

  // 只在进入页面时判断一次要不要恢复
  const [restorePatch] = useState(() =>
    getTicketListRestorePatch(search, readStoredPrefs(storageKey))
  )
  const restoreStartedRef = useRef(false)
  const restoreAppliedRef = useRef(restorePatch === null)

  useEffect(() => {
    if (!restorePatch || restoreStartedRef.current) return
    restoreStartedRef.current = true
    navigate({
      replace: true,
      search: (previous) => ({ ...previous, ...restorePatch }),
    })
  }, [navigate, restorePatch])

  const hasListParams = hasTicketListSearchParams(search)
  const serializedPrefs = JSON.stringify(ticketListPrefsFromSearch(search))

  useEffect(() => {
    // 上次视图还没写进 URL 时，URL 仍是空的默认视图，不能拿它把记住的视图覆盖掉
    if (!restoreAppliedRef.current) {
      if (!hasListParams) return
      restoreAppliedRef.current = true
    }
    if (typeof window === 'undefined') return
    try {
      window.localStorage.setItem(storageKey, serializedPrefs)
    } catch {
      /* localStorage 不可用（隐私模式 / 配额）时不影响列表功能 */
    }
  }, [storageKey, serializedPrefs, hasListParams])
}
