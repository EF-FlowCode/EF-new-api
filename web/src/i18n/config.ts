import i18n from 'i18next'
import LanguageDetector from 'i18next-browser-languagedetector'
import { initReactI18next } from 'react-i18next'
import {
  FALLBACK_LANGUAGE,
  SUPPORTED_LANGUAGES,
  resolveStartupLanguage,
  type SupportedLanguage,
} from './languages'
import {
  createLazyLocaleBackend,
  settleWithin,
  type LocaleLoader,
} from './lazy-locale'
import en from './locales/en.json'

// eflow: 只有英文（fallbackLng，别的语言缺 key 时靠它兜底）随入口同步打包；其余语言各自一个
// chunk，用到才下载。新增语言时在这里加一行，并同步 languages.ts 的 SUPPORTED_LANGUAGES。
const localeLoaders: Record<
  Exclude<SupportedLanguage, typeof FALLBACK_LANGUAGE>,
  LocaleLoader
> = {
  zh: () =>
    import(/* webpackChunkName: "locale-zh" */ './locales/zh.json').then(
      (locale) => locale.default.translation
    ),
  fr: () =>
    import(/* webpackChunkName: "locale-fr" */ './locales/fr.json').then(
      (locale) => locale.default.translation
    ),
  ru: () =>
    import(/* webpackChunkName: "locale-ru" */ './locales/ru.json').then(
      (locale) => locale.default.translation
    ),
  ja: () =>
    import(/* webpackChunkName: "locale-ja" */ './locales/ja.json').then(
      (locale) => locale.default.translation
    ),
  vi: () =>
    import(/* webpackChunkName: "locale-vi" */ './locales/vi.json').then(
      (locale) => locale.default.translation
    ),
}

// 与 bootstrap/resource-recovery.js 读的是同一个 key。
const LANGUAGE_STORAGE_KEY = 'i18nextLng'

// 非英文界面首次渲染前最多等语言包这么久，超时就先用英文渲染。略长于资源恢复脚本的自动重试
// （1s + 2s + 4s），偶发的下载失败自动重试成功时不会先闪一下英文。
const STARTUP_LOCALE_TIMEOUT_MS = 8000

/** 上次选的语言和浏览器语言。必须在 init 之前读：init 会先把英文写进 localStorage。 */
function readLanguagePreference() {
  let storedLanguage: string | null = null
  try {
    storedLanguage = localStorage.getItem(LANGUAGE_STORAGE_KEY)
  } catch {
    // 隐私模式等场景下 storage 不可用，按浏览器语言走。
  }
  let browserLanguages: readonly string[] = []
  if (typeof navigator !== 'undefined') {
    browserLanguages = navigator.languages?.length
      ? navigator.languages
      : [navigator.language]
  }
  return { storedLanguage, browserLanguages }
}

const startupLanguage = resolveStartupLanguage(readLanguagePreference())

i18n
  .use(createLazyLocaleBackend(localeLoaders))
  .use(LanguageDetector)
  .use(initReactI18next)
  .init({
    resources: { [FALLBACK_LANGUAGE]: en },
    // 英文内置，其余语言走上面的 backend 按需加载。
    partialBundledLanguages: true,
    // 语言包加载失败不在 i18next 这层自动重试，见 createLazyLocaleBackend。
    maxRetries: 0,
    // 先用内置的英文同步完成初始化（i18n 任何时候都可用，组件不会因为语言包没到而挂起），
    // 真正的界面语言由下面的 i18nReady 切过去。
    lng: FALLBACK_LANGUAGE,
    fallbackLng: FALLBACK_LANGUAGE,
    supportedLngs: [...SUPPORTED_LANGUAGES],
    load: 'languageOnly', // Convert zh-CN -> zh
    nsSeparator: false, // Allow literal colons in keys (e.g., URLs, labels)
    debug: import.meta.env.DEV,
    interpolation: {
      escapeValue: false, // not needed for react as it escapes by default
    },
    detection: {
      order: ['localStorage', 'navigator'],
      lookupLocalStorage: LANGUAGE_STORAGE_KEY,
      caches: ['localStorage'],
    },
  })

// eflow: <html lang> 跟随界面语言，避免中文界面被浏览器当成英文页提示或自动翻译
function syncDocumentLang() {
  if (typeof document === 'undefined') return
  const lng = i18n.resolvedLanguage || i18n.language
  if (lng) document.documentElement.lang = lng === 'zh' ? 'zh-CN' : lng
}
i18n.on('languageChanged', syncDocumentLang)
syncDocumentLang()

/**
 * eflow: 界面语言就绪。main.tsx 等它落定后再首次渲染，非英文界面不会先闪一下英文。
 * 不会 reject：语言包取不到或超时都放行，用英文兜底渲染；超时后语言包若又到了（比如用户在
 * 资源恢复面板点了重试），界面会自动切到该语言。
 */
export const i18nReady: Promise<void> =
  startupLanguage === FALLBACK_LANGUAGE
    ? Promise.resolve()
    : settleWithin(
        i18n.changeLanguage(startupLanguage),
        STARTUP_LOCALE_TIMEOUT_MS
      )

export default i18n
