import assert from 'node:assert/strict'
import { test } from 'node:test'
import {
  FALLBACK_LANGUAGE,
  SUPPORTED_LANGUAGES,
  resolveStartupLanguage,
  toSupportedLanguage,
} from './languages'

test('语言代码只看主语言，地区和大小写不影响', () => {
  assert.equal(toSupportedLanguage('zh'), 'zh')
  assert.equal(toSupportedLanguage('zh-CN'), 'zh')
  assert.equal(toSupportedLanguage('zh_TW'), 'zh')
  assert.equal(toSupportedLanguage('ZH-Hant-HK'), 'zh')
  assert.equal(toSupportedLanguage(' fr-CA '), 'fr')
  assert.equal(toSupportedLanguage('en-US'), 'en')
})

test('不支持或空的语言代码返回 undefined', () => {
  for (const code of ['de', 'de-DE', 'zhx', '', null, undefined]) {
    assert.equal(toSupportedLanguage(code), undefined)
  }
})

test('上次选的语言优先于浏览器语言', () => {
  assert.equal(
    resolveStartupLanguage({
      storedLanguage: 'ja',
      browserLanguages: ['zh-CN', 'en'],
    }),
    'ja'
  )
  // 旧版本可能存过带地区的代码
  assert.equal(
    resolveStartupLanguage({
      storedLanguage: 'zh-CN',
      browserLanguages: ['en-US'],
    }),
    'zh'
  )
  // 用户明确选过英文时不跟浏览器走
  assert.equal(
    resolveStartupLanguage({
      storedLanguage: 'en',
      browserLanguages: ['zh-CN'],
    }),
    'en'
  )
})

test('没存过语言时按浏览器语言的优先顺序取第一个支持的', () => {
  assert.equal(
    resolveStartupLanguage({
      storedLanguage: null,
      browserLanguages: ['zh-CN', 'zh', 'en'],
    }),
    'zh'
  )
  assert.equal(
    resolveStartupLanguage({ browserLanguages: ['de-DE', 'ru-RU', 'fr'] }),
    'ru'
  )
})

test('存的语言不支持时退到浏览器语言', () => {
  assert.equal(
    resolveStartupLanguage({
      storedLanguage: 'de',
      browserLanguages: ['vi-VN'],
    }),
    'vi'
  )
})

test('都不支持或什么都没有时用英文', () => {
  assert.equal(
    resolveStartupLanguage({
      storedLanguage: 'de',
      browserLanguages: ['es-ES', 'pt'],
    }),
    FALLBACK_LANGUAGE
  )
  assert.equal(resolveStartupLanguage({}), FALLBACK_LANGUAGE)
  assert.equal(
    resolveStartupLanguage({ storedLanguage: '', browserLanguages: [] }),
    FALLBACK_LANGUAGE
  )
})

test('每门支持的语言都能作为启动语言', () => {
  for (const language of SUPPORTED_LANGUAGES) {
    assert.equal(resolveStartupLanguage({ storedLanguage: language }), language)
  }
})
