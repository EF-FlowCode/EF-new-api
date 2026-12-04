import { createInstance } from 'i18next'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import { FALLBACK_LANGUAGE, SUPPORTED_LANGUAGES } from './languages'
import {
  createLazyLocaleBackend,
  settleWithin,
  switchLanguage,
  type LocaleLoader,
} from './lazy-locale'

const zh = { Hello: '你好' }
const fr = { Hello: 'Bonjour' }

// 与 config.ts 的 init 参数保持一致：英文内置，其余语言走按需加载的 backend。
function createI18n(loaders: Partial<Record<string, LocaleLoader>>) {
  const i18n = createInstance()
  i18n.use(createLazyLocaleBackend(loaders)).init({
    resources: {
      en: { translation: { Hello: 'Hello', OnlyEnglish: 'Only English' } },
    },
    partialBundledLanguages: true,
    maxRetries: 0,
    lng: 'en',
    fallbackLng: 'en',
    supportedLngs: ['en', 'zh', 'fr'],
    load: 'languageOnly',
    nsSeparator: false,
  })
  return i18n
}

function deferred<T>() {
  let resolve!: (value: T) => void
  let reject!: (reason: unknown) => void
  const promise = new Promise<T>((res, rej) => {
    resolve = res
    reject = rej
  })
  return { promise, resolve, reject }
}

test('英文内置：init 同步完成，不加载任何语言包', () => {
  let calls = 0
  const i18n = createI18n({
    zh: async () => {
      calls++
      return zh
    },
  })
  // 首次渲染依赖这一点：没初始化完时 useTranslation 会挂起整棵树。
  assert.equal(i18n.isInitialized, true)
  assert.equal(i18n.language, 'en')
  assert.equal(i18n.t('Hello'), 'Hello')
  assert.equal(calls, 0)
})

test('切到某门语言时才加载它的语言包，只加载一次，缺的 key 用英文兜底', async () => {
  let calls = 0
  const i18n = createI18n({
    zh: async () => {
      calls++
      return zh
    },
  })
  await i18n.changeLanguage('zh')
  assert.equal(calls, 1)
  assert.equal(i18n.language, 'zh')
  assert.equal(i18n.resolvedLanguage, 'zh')
  assert.equal(i18n.t('Hello'), '你好')
  assert.equal(i18n.t('OnlyEnglish'), 'Only English')

  await i18n.changeLanguage('en')
  assert.equal(i18n.t('Hello'), 'Hello')
  await i18n.changeLanguage('zh')
  assert.equal(i18n.t('Hello'), '你好')
  assert.equal(calls, 1)
})

test('zh-CN 这类带地区的代码加载的是 zh 语言包', async () => {
  const requested: string[] = []
  const i18n = createI18n({
    zh: async () => {
      requested.push('zh')
      return zh
    },
  })
  await i18n.changeLanguage('zh-CN')
  assert.deepEqual(requested, ['zh'])
  assert.equal(i18n.resolvedLanguage, 'zh')
  assert.equal(i18n.t('Hello'), '你好')
})

test('语言包加载期间界面保持原语言，到位后才切换', async () => {
  const pack = deferred<typeof zh>()
  const i18n = createI18n({ zh: () => pack.promise })
  const changed: string[] = []
  i18n.on('languageChanged', (language) => changed.push(language))

  const switching = i18n.changeLanguage('zh')
  await Promise.resolve()
  assert.equal(i18n.language, 'en')
  assert.equal(i18n.t('Hello'), 'Hello')
  assert.deepEqual(changed, [])

  pack.resolve(zh)
  await switching
  assert.equal(i18n.language, 'zh')
  assert.equal(i18n.t('Hello'), '你好')
  assert.deepEqual(changed, ['zh'])
})

test('语言包加载失败：不抛错、不自动重试、文案回落英文，之后再切会重新加载', async () => {
  let calls = 0
  const i18n = createI18n({
    zh: async () => {
      if (++calls === 1) throw new Error('network down')
      return zh
    },
  })
  await i18n.changeLanguage('zh')
  assert.equal(calls, 1)
  assert.equal(i18n.hasResourceBundle('zh', 'translation'), false)
  // <html lang> 取的是 resolvedLanguage，所以此时仍标成英文页。
  assert.equal(i18n.resolvedLanguage, 'en')
  assert.equal(i18n.t('Hello'), 'Hello')

  await i18n.changeLanguage('zh')
  assert.equal(calls, 2)
  assert.equal(i18n.resolvedLanguage, 'zh')
  assert.equal(i18n.t('Hello'), '你好')
})

test('switchLanguage：取到语言包才切换，取不到时保持原语言', async () => {
  let failZh = true
  const i18n = createI18n({
    zh: async () => {
      if (failZh) throw new Error('network down')
      return zh
    },
    fr: async () => fr,
  })
  assert.equal(await switchLanguage(i18n, 'fr'), 'switched')
  assert.equal(i18n.language, 'fr')

  assert.equal(await switchLanguage(i18n, 'zh'), 'failed')
  assert.equal(i18n.language, 'fr')
  assert.equal(i18n.t('Hello'), 'Bonjour')

  failZh = false
  assert.equal(await switchLanguage(i18n, 'zh'), 'switched')
  assert.equal(i18n.language, 'zh')
  assert.equal(i18n.t('Hello'), '你好')

  assert.equal(await switchLanguage(i18n, 'en'), 'switched')
  assert.equal(i18n.t('Hello'), 'Hello')
})

test('switchLanguage：等待期间又切了别的语言，以后一次为准', async () => {
  const pack = deferred<typeof zh>()
  const i18n = createI18n({ zh: () => pack.promise, fr: async () => fr })

  const first = switchLanguage(i18n, 'zh')
  assert.equal(await switchLanguage(i18n, 'fr'), 'switched')
  pack.resolve(zh)
  assert.equal(await first, 'superseded')
  assert.equal(i18n.language, 'fr')
  assert.equal(i18n.t('Hello'), 'Bonjour')
})

test('settleWithin：成功、失败、超时都放行，不会 reject', async () => {
  await settleWithin(Promise.resolve('ok'), 60_000)
  await settleWithin(Promise.reject(new Error('boom')), 60_000)

  const never = new Promise(() => undefined)
  const startedAt = Date.now()
  await settleWithin(never, 20)
  assert.ok(Date.now() - startedAt >= 15)
})

test('config.ts 只静态引入英文语言包，其余语言都用 import() 按需加载', () => {
  const source = readFileSync(new URL('./config.ts', import.meta.url), 'utf8')
  const staticImports = [
    ...source.matchAll(/^import\s[^(\n]*'\.\/locales\/(\w+)\.json'/gm),
  ].map((match) => match[1])
  const dynamicImports = [
    ...source.matchAll(
      /import\(\s*(?:\/\*[\s\S]*?\*\/\s*)?'\.\/locales\/(\w+)\.json'\s*\)/g
    ),
  ].map((match) => match[1])

  assert.deepEqual(staticImports, [FALLBACK_LANGUAGE])
  assert.deepEqual(
    dynamicImports.sort(),
    SUPPORTED_LANGUAGES.filter(
      (language) => language !== FALLBACK_LANGUAGE
    ).sort()
  )
})
