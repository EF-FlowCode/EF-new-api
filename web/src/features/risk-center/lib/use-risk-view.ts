import { getRouteApi } from '@tanstack/react-router'
import { type RiskTab, resolveRiskView, riskViewSearchValue } from './tabs'

const route = getRouteApi('/_authenticated/risk-center/')

/**
 * 当前外层标签下的内层视图，读写 URL 的 `view` 参数。
 * 返回 [当前视图, 切换视图]；切换只改 view，各表自己的分页 / 筛选参数原样保留。
 */
export function useRiskView<T extends RiskTab>(tab: T) {
  const view = resolveRiskView(
    tab,
    route.useSearch({ select: (search) => search.view })
  )
  const navigate = route.useNavigate()
  const setView = (next: string) => {
    void navigate({
      search: (previous) => ({
        ...previous,
        view: riskViewSearchValue(tab, next),
      }),
    })
  }
  return [view, setView] as const
}
