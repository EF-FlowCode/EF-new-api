import { useCallback } from 'react'
import { useNavigate, useSearch } from '@tanstack/react-router'
import type { NavigateFn } from '@/hooks/use-table-url-state'

/**
 * eflow: 管理端标签内的列表用的 search / navigate（给 useServerTable / useTableUrlState）。
 * 所有标签都挂在 /admin/$object/$tab 下，筛选与分页参数直接放进这个路由的 search。
 * 替代各 feature 里 getRouteApi('/_authenticated/<旧路由>/')。
 */
export function useAdminTableRoute(): {
  search: Record<string, unknown>
  navigate: NavigateFn
} {
  const search = useSearch({
    from: '/_authenticated/admin/$object/$tab',
  }) as Record<string, unknown>
  const nav = useNavigate({ from: '/admin/$object/$tab' })
  const navigate = useCallback<NavigateFn>(
    (opts) =>
      void nav({
        search: opts.search as never,
        replace: opts.replace,
      }),
    [nav]
  )
  return { search, navigate }
}
