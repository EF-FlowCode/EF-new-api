// 登录后跳转目标来自 URL 里的 `redirect` 参数，任何人都能拼出带这个参数的链接。
// 路由库的 navigate / redirect 遇到能解析成绝对地址的 `to` 会直接整页跳转，所以这里只放行
// 站内路径，其余一律退回 fallback。

// 只用来验证「按浏览器的解析规则仍然落在同一个源」，域名本身没有意义。
const PROBE_ORIGIN = 'http://safe-redirect.invalid'

function hasControlChar(value: string): boolean {
  for (let i = 0; i < value.length; i++) {
    const code = value.charCodeAt(i)
    if (code <= 0x1f || code === 0x7f) return true
  }
  return false
}

/**
 * Return `value` when it is a same-site path, otherwise `fallback`.
 *
 * Accepted: a string starting with a single `/` (`/dashboard?x=1#top`).
 * Rejected: non-strings, empty strings, absolute or scheme-relative URLs
 * (`https://evil`, `//evil`, `javascript:alert(1)`), anything containing a
 * backslash (`/\evil` is read as `//evil` by browsers) or a control character
 * (browsers strip tabs and newlines before resolving a URL).
 */
export function safeRedirectPath(value: unknown, fallback: string): string {
  if (typeof value !== 'string' || value.length === 0) return fallback
  if (value[0] !== '/' || value[1] === '/') return fallback
  if (value.includes('\\') || hasControlChar(value)) return fallback

  try {
    if (new URL(value, PROBE_ORIGIN).origin !== PROBE_ORIGIN) return fallback
  } catch {
    return fallback
  }
  return value
}
