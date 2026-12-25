/* eflow: 渠道表的测试时间跟随界面语言，切换语言后立即更新。 */
import type { ReactNode } from 'react'
import { act, cleanup, render } from '@testing-library/react'
import { createInstance } from 'i18next'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { afterEach, test } from 'node:test'
import { I18nextProvider } from 'react-i18next'
import { useChannelsColumns } from '../channels-columns'

afterEach(() => cleanup())

const TEST_TIME = Math.floor(Date.now() / 1000) - 2 * 3600 - 60

function readLocale(lang: string): { translation: Record<string, string> } {
  return JSON.parse(
    readFileSync(
      new URL(`../../../../i18n/locales/${lang}.json`, import.meta.url),
      'utf8'
    )
  )
}

function Cell({ column }: { column: string }) {
  const definition = useChannelsColumns().find(
    (item) => 'accessorKey' in item && item.accessorKey === column
  )
  const values = { test_time: TEST_TIME, response_time: 500 }
  const cell = definition?.cell as (context: unknown) => ReactNode
  return cell({
    row: {
      original: values,
      getValue: (key: keyof typeof values) => values[key],
    },
  })
}

for (const column of ['response_time', 'test_time']) {
  test(`${column} shows the test time in the interface language`, async () => {
    const i18n = createInstance()
    await i18n.init({
      lng: 'en',
      fallbackLng: 'en',
      resources: {
        en: readLocale('en'),
        zh: readLocale('zh'),
        fr: readLocale('fr'),
      },
      keySeparator: false,
      interpolation: { escapeValue: false },
    })
    const view = render(
      <I18nextProvider i18n={i18n}>
        <Cell column={column} />
      </I18nextProvider>
    )
    assert.match(view.container.textContent ?? '', /2 hours ago/)
    await act(() => i18n.changeLanguage('zh'))
    assert.match(view.container.textContent ?? '', /2\s*小时前/)
    await act(() => i18n.changeLanguage('fr'))
    assert.match(view.container.textContent ?? '', /il y a 2 heures/)
  })
}
