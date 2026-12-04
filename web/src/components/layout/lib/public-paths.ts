// eflow: 统一壳内访客也能浏览的公开页前缀。路由守卫据此放行访客，
// 已认证布局据此决定退出登录后是否继续挂载页面。
export const PUBLIC_PREFIXES = ['/pricing', '/group-monitoring', '/leaderboard']

export function isPublicPath(pathname: string): boolean {
  return PUBLIC_PREFIXES.some(
    (p) => pathname === p || pathname.startsWith(p + '/')
  )
}

// 退出登录（或会话失效被清空）后，非公开页必须卸载：否则页面里的查询会在跳转前
// 用空凭据重新请求，弹出“会话已过期”/“invalid access token”。公开页访客本就可看，保留。
export function shouldRenderAuthenticatedShell(
  signedIn: boolean,
  pathname: string
): boolean {
  return signedIn || isPublicPath(pathname)
}
