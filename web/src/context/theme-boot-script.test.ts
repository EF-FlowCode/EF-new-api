import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import path from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'
import { DEFAULT_THEME, THEME_COOKIE_NAME, THEMES } from './theme-constants'

// index.html 的内联脚本要在 React 挂载前套上主题；Dark Reader 只在加载时检测一次 html.dark。
const html = readFileSync(
  path.resolve(
    path.dirname(fileURLToPath(import.meta.url)),
    '../../index.html'
  ),
  'utf8'
)
const bootScript =
  html.match(/<script data-boot="theme">([\s\S]*?)<\/script>/)?.[1] ?? ''

function runBootScript(cookie: string) {
  const attrs: Record<string, string> = {}
  const classes = new Set<string>()
  const document = {
    cookie,
    documentElement: {
      setAttribute: (name: string, value: string) => {
        attrs[name] = value
      },
      classList: { add: (name: string) => classes.add(name) },
    },
  }
  new Function('document', bootScript)(document)
  return { theme: attrs['data-theme'], dark: classes.has('dark') }
}

test('首帧脚本存在', () => {
  assert.ok(bootScript.includes(THEME_COOKIE_NAME))
})

test('每个已存主题都在首帧前套上，只有夜阑加 .dark', () => {
  for (const theme of THEMES) {
    assert.deepEqual(
      runBootScript(`other=1; ${THEME_COOKIE_NAME}=${theme}; x=y`),
      { theme, dark: theme === 'midnight' }
    )
  }
})

test('没有或无效的主题 cookie 回退到默认主题', () => {
  for (const cookie of [
    '',
    `${THEME_COOKIE_NAME}=sepia`,
    `x${THEME_COOKIE_NAME}=midnight`,
  ]) {
    assert.deepEqual(runBootScript(cookie), {
      theme: DEFAULT_THEME,
      dark: false,
    })
  }
})
