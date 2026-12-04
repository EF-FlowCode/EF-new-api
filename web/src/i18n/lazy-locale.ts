// eflow: 语言包按需加载的三个零件。不引用任何语言包，也不碰全局 i18next 实例，便于单测。
import type { BackendModule, ResourceKey, i18n as I18n } from 'i18next'
import { toSupportedLanguage } from './languages'

/** 取回一门语言 `translation` 命名空间的全部文案。 */
export type LocaleLoader = () => Promise<ResourceKey>

/**
 * i18next 自定义 backend：切到某门语言时才调用它的 loader（生产构建里是一个独立 chunk）。
 * 英文在 init 的 `resources` 里内置，不经过这里。
 */
export function createLazyLocaleBackend(
  loaders: Partial<Record<string, LocaleLoader>>
): BackendModule {
  return {
    type: 'backend',
    init: () => undefined,
    read(language, _namespace, callback) {
      const load = loaders[toSupportedLanguage(language) ?? language]
      if (!load) {
        callback(new Error(`No locale pack for "${language}"`), false)
        return
      }
      load().then(
        (translation) => callback(null, translation),
        // 第二个参数给 true：i18next 把这次记成“可重试的失败”而不是永久失败，
        // 之后再切到这门语言会重新加载。要配合 init 的 `maxRetries: 0`，否则 i18next
        // 会自己再重试 5 次（chunk 下载失败已经由资源恢复脚本重试过了）。
        (error) => callback(error, true)
      )
    },
  }
}

type SwitchLanguageResult = 'switched' | 'failed' | 'superseded'

/**
 * 切换界面语言：先取语言包，取到了才真正切过去。
 * - `switched`：已切换。
 * - `failed`：语言包没取到，界面保持原来的语言。
 * - `superseded`：等待期间又切了别的语言，以后一次为准，这一次不算数。
 *
 * `i18n` 要传 i18next 实例本身（`import i18next from 'i18next'`），不要传 useTranslation()
 * 返回的 i18n：那是渲染时的快照副本，切换完成后它的 `language` 不会变。
 */
export async function switchLanguage(
  i18n: I18n,
  code: string
): Promise<SwitchLanguageResult> {
  const previous = i18n.language
  await i18n.changeLanguage(code)
  if (i18n.language !== code) return 'superseded'
  if (i18n.hasResourceBundle(code, 'translation')) return 'switched'
  // 语言包没取到时 i18next 仍会把当前语言记成目标语言（文案却是英文兜底），改回原来的语言。
  if (previous && previous !== code) await i18n.changeLanguage(previous)
  return 'failed'
}

/** 等 promise 落定，但最多等 timeoutMs。成功、失败、超时都 resolve，不会 reject。 */
export function settleWithin(
  promise: PromiseLike<unknown>,
  timeoutMs: number
): Promise<void> {
  return new Promise((resolve) => {
    const timer = setTimeout(resolve, timeoutMs)
    const done = () => {
      clearTimeout(timer)
      resolve()
    }
    promise.then(done, done)
  })
}
