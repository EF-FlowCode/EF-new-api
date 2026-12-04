// 令牌搜索关键词的包装规则，对应后端 model/token.go 的 sanitizeLikePattern /
// SearchUserTokens：
// - 关键词不含 % 时，后端按名称「全等」匹配；
// - 含 % 时做 LIKE 模糊匹配，但去掉 % 之后至少要剩 2 个字节（`!` 和 `_` 会先被
//   转义成两个字节，一个汉字是 3 个字节），最多 2 个 %，且不允许连续的 %%；
// - 令牌数量超过上限的用户带 % 搜索会被后端拒绝。
//
// 所以前端把普通关键词包成 `%关键词%` 来得到「包含匹配」；长度不够模糊匹配下限的
// 关键词原样发出（后端按全等匹配）；用户自己写了 % 的关键词视为手写通配，原样发出。

const FUZZY_MIN_BYTES = 2

export interface TokenSearchKeyword {
  /** 实际发给后端的 keyword */
  keyword: string
  /** 是否由前端包了一层 %…%（被后端拒绝时可以退回 exact 再查一次） */
  wrapped: boolean
  /** 去掉首尾空白后的原始关键词，用于全等匹配兜底 */
  exact: string
}

function backendPatternByteLength(keyword: string): number {
  const escaped = keyword.replaceAll('!', '!!').replaceAll('_', '!_')
  return new TextEncoder().encode(escaped).length
}

export function buildTokenSearchKeyword(raw: string): TokenSearchKeyword {
  const exact = raw.trim()
  if (!exact || exact.includes('%')) {
    return { keyword: exact, wrapped: false, exact }
  }
  if (backendPatternByteLength(exact) < FUZZY_MIN_BYTES) {
    return { keyword: exact, wrapped: false, exact }
  }
  return { keyword: `%${exact}%`, wrapped: true, exact }
}
