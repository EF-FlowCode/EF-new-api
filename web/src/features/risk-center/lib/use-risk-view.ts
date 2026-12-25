import { useSearch, useNavigate } from '@tanstack/react-router'
import { type RiskTab, resolveRiskView, riskViewSearchValue } from './tabs'

// eflow: 宽松读取 search，兼容 /risk-center 与 /admin/security/*。

/**
 * 当前外层标签下的内层视图，读写 URL 的 `view` 参数。
 * 返回 [当前视图, 切换视图]；切换只改 view，各表自己的分页 / 筛选参数原样保留。
 */
export function useRiskView<T extends RiskTab>(tab: T) {
  const view = resolveRiskView(
    tab,
    (useSearch({ strict: false }) as { view?: string }).view ?? undefined
  )
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  const navigate = useNavigate() as unknown as (opts: any) => void
  const setView = (next: string) => {
    void navigate({
      search: (previous: Record<string, unknown>) => ({
        ...previous,
        view: riskViewSearchValue(tab, next),
      }),
    })
  }
  return [view, setView] as const
}
