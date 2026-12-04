import type { NavGroup, NavItem } from '../types'

// eflow: 访客（未登录）只看到公开页入口（模型广场 / 排行榜 / 分组监控）；
// external:true 的外链（例：文档站）也放行——这类链接不受本站鉴权约束。
export const GUEST_VISIBLE_URLS: ReadonlySet<string> = new Set([
  '/pricing',
  '/leaderboard',
  '/group-monitoring',
])

// 角色过滤是 item-level：未设置 minRole 的项登录用户都可见；设置了 minRole 的项
// 仅 role >= minRole 可见；collapsible 项按 minRole 过滤子项，子项全空则整项隐藏。
export function filterNavGroupsByRole(
  groups: NavGroup[],
  role: number
): NavGroup[] {
  const allowItem = (item: { minRole?: number }) =>
    item.minRole === undefined || role >= item.minRole
  return groups
    .map((group) => {
      const items = group.items
        .map((item) => {
          if ('items' in item && item.items) {
            const subs = item.items.filter((s) => allowItem(s))
            if (subs.length === 0) return null
            return { ...item, items: subs }
          }
          return allowItem(item) ? item : null
        })
        .filter((it): it is NavItem => it !== null)
      return { ...group, items }
    })
    .filter((group) => group.items.length > 0)
}

export function filterNavGroupsForGuest(groups: NavGroup[]): NavGroup[] {
  return groups
    .map((group) => ({
      ...group,
      items: group.items.filter(
        (item) =>
          'url' in item &&
          (GUEST_VISIBLE_URLS.has(item.url ?? '') ||
            (item as NavItem & { external?: boolean }).external === true)
      ),
    }))
    .filter((group) => group.items.length > 0)
}
