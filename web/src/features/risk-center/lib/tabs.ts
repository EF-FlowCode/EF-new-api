/**
 * 风险中心的标签状态：外层标签写进 URL 的 `tab`，内层视图写进 `view`，
 * 刷新、前进后退和分享链接都能回到同一处。默认项不写进 URL。
 */

export const RISK_TABS = ['distribution', 'moderation', 'enforcement'] as const
export type RiskTab = (typeof RISK_TABS)[number]

/** 每个外层标签下的内层视图；第一项是默认视图 */
export const RISK_VIEWS = {
  distribution: ['rules', 'subjects', 'incidents', 'detect'],
  moderation: ['config', 'rules', 'incidents', 'debug'],
  enforcement: ['config', 'counters', 'incidents'],
} as const
export type RiskView<T extends RiskTab> = (typeof RISK_VIEWS)[T][number]

/** 所有内层视图 id 的并集，供路由 search schema 校验 */
export const RISK_VIEW_IDS = [
  'rules',
  'subjects',
  'incidents',
  'detect',
  'config',
  'debug',
  'counters',
] as const
export type RiskViewId = (typeof RISK_VIEW_IDS)[number]

export const RISK_DEFAULT_TAB: RiskTab = RISK_TABS[0]

export function resolveRiskTab(value: unknown): RiskTab {
  return RISK_TABS.find((tab) => tab === value) ?? RISK_DEFAULT_TAB
}

/** URL 里的 view 不属于当前标签（或没写）时，落到该标签的默认视图 */
export function resolveRiskView<T extends RiskTab>(
  tab: T,
  value: unknown
): RiskView<T> {
  const views: readonly RiskViewId[] = RISK_VIEWS[tab]
  const match = views.find((view) => view === value) ?? views[0]
  return match as RiskView<T>
}

/** 写进 URL 的 tab 值：默认标签写 undefined，保持链接干净 */
export function riskTabSearchValue(value: unknown): RiskTab | undefined {
  const tab = resolveRiskTab(value)
  return tab === RISK_DEFAULT_TAB ? undefined : tab
}

/** 写进 URL 的 view 值：默认视图写 undefined */
export function riskViewSearchValue(
  tab: RiskTab,
  value: unknown
): RiskViewId | undefined {
  const view: RiskViewId = resolveRiskView(tab, value)
  return view === RISK_VIEWS[tab][0] ? undefined : view
}
