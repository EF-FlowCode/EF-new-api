// eflow: 界面语言清单与启动语言判定。只放纯函数，不引用任何语言包，便于单测。

/** 英文随入口同步打包，其它语言缺 key 时用它兜底。 */
export const FALLBACK_LANGUAGE = 'en'

export const SUPPORTED_LANGUAGES = ['en', 'zh', 'fr', 'ru', 'ja', 'vi'] as const

export type SupportedLanguage = (typeof SUPPORTED_LANGUAGES)[number]

/**
 * 把语言代码收成语言包的名字：只看主语言（zh-CN / zh_TW / zh-Hant-TW → zh），
 * 与 i18next 的 `load: 'languageOnly'` 口径一致。不在支持列表里返回 undefined。
 */
export function toSupportedLanguage(
  code: string | null | undefined
): SupportedLanguage | undefined {
  if (!code) return undefined
  const primary = code.trim().replace(/_/g, '-').split('-')[0].toLowerCase()
  return SUPPORTED_LANGUAGES.find((language) => language === primary)
}

/**
 * 决定启动时用（也就是要加载）哪门语言：先看上次选的（localStorage 的 i18nextLng），
 * 再按浏览器语言的优先顺序找第一个支持的，都不支持就用英文。
 */
export function resolveStartupLanguage(input: {
  storedLanguage?: string | null
  browserLanguages?: readonly string[]
}): SupportedLanguage {
  const candidates = [input.storedLanguage, ...(input.browserLanguages ?? [])]
  for (const candidate of candidates) {
    const language = toSupportedLanguage(candidate)
    if (language) return language
  }
  return FALLBACK_LANGUAGE
}
