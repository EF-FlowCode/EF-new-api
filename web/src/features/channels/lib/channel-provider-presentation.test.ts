/*
 * eflow: provider picker copy — every channel type has a presentation entry
 * and every key it passes to t() at runtime is registered in all locales.
 */
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import {
  CHANNEL_PROVIDER_PRESENTATION,
  CHANNEL_TYPES,
  EFLOW_MEDIA_CHANNEL_TYPES,
  LEGACY_CHANNEL_TYPES,
} from '../constants'

// Read the files like locales.test.ts does (no shared JSON module state).
const locales = Object.fromEntries(
  ['en', 'zh', 'fr', 'ja', 'ru', 'vi'].map((lang) => {
    const text = readFileSync(
      new URL(`../../../i18n/locales/${lang}.json`, import.meta.url),
      'utf8'
    )
    return [
      lang,
      (
        JSON.parse(text.charCodeAt(0) === 0xfeff ? text.slice(1) : text) as {
          translation: Record<string, string>
        }
      ).translation,
    ]
  })
)

test('every channel type except Unknown has provider copy', () => {
  const missing = Object.keys(CHANNEL_TYPES)
    .map(Number)
    .filter((type) => type !== 0 && !CHANNEL_PROVIDER_PRESENTATION[type])
  assert.deepEqual(missing, [])
})

test('provider copy keys are registered in all six locales', () => {
  const keys = new Set<string>()
  for (const entry of Object.values(CHANNEL_PROVIDER_PRESENTATION)) {
    if (!entry) continue
    keys.add(entry.descriptionKey)
    if (entry.detailKey) keys.add(entry.detailKey)
    if (entry.badge) keys.add(entry.badge.labelKey)
  }
  const missing: string[] = []
  for (const [lang, translation] of Object.entries(locales)) {
    for (const key of keys) {
      if (!(key in translation)) missing.push(`${lang}: ${key}`)
    }
  }
  assert.deepEqual(missing, [])
})

test('legacy types are marked deprecated and eflow types have their own copy', () => {
  for (const type of LEGACY_CHANNEL_TYPES) {
    assert.equal(
      CHANNEL_PROVIDER_PRESENTATION[type]?.badge?.labelKey,
      'Deprecated'
    )
  }
  // Advanced Custom lives on type 8 in eflow, so 8 is not deprecated.
  assert.equal(
    CHANNEL_PROVIDER_PRESENTATION[8]?.badge?.labelKey,
    'Flexible integration'
  )
  for (const type of [57, 62, 63, ...EFLOW_MEDIA_CHANNEL_TYPES]) {
    assert.ok(CHANNEL_PROVIDER_PRESENTATION[type]?.descriptionKey, `#${type}`)
    assert.equal(CHANNEL_PROVIDER_PRESENTATION[type]?.badge, undefined)
  }
})
