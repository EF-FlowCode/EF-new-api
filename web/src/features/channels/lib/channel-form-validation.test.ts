import assert from 'node:assert/strict'
import { describe, test } from 'node:test'
import {
  CHANNEL_FORM_DEFAULT_VALUES,
  channelFormSchema,
  isOptionalStatusCodeMapping,
  VALIDATION_MESSAGES,
  type ChannelFormValues,
} from './channel-form'

const base: ChannelFormValues = {
  ...CHANNEL_FORM_DEFAULT_VALUES,
  name: 'n',
  models: 'm',
}

/** field → messages of every issue the schema reports for the values. */
function issues(values: Partial<ChannelFormValues>): Record<string, string[]> {
  const result = channelFormSchema.safeParse({ ...base, ...values })
  const out: Record<string, string[]> = {}
  if (result.success) return out
  for (const issue of result.error.issues) {
    const field = String(issue.path[0])
    ;(out[field] ??= []).push(issue.message)
  }
  return out
}

const CODEX_KEY = JSON.stringify({ access_token: 'at', account_id: 'acc' })

describe('channel form validations ported from upstream', () => {
  test('`other` is required for types 3 / 18 / 21 / 39 / 41 / 49', () => {
    for (const type of [3, 18, 21, 39, 41, 49]) {
      const result = issues({ type, other: '  ', base_url: 'https://x' })
      assert.deepEqual(
        result.other,
        [VALIDATION_MESSAGES.OTHER_REQUIRED],
        `type ${type}`
      )
      assert.equal(
        issues({ type, other: 'v', base_url: 'https://x' }).other,
        undefined
      )
    }
    assert.equal(issues({ type: 1, other: '' }).other, undefined)
  })

  test('Codex: a typed credential must be JSON with access_token and account_id', () => {
    assert.deepEqual(issues({ type: 57, key: 'sk-plain' }).key, [
      VALIDATION_MESSAGES.CODEX_CREDENTIAL,
    ])
    assert.deepEqual(
      issues({ type: 57, key: JSON.stringify({ access_token: 'at' }) }).key,
      [VALIDATION_MESSAGES.CODEX_CREDENTIAL]
    )
    assert.deepEqual(
      issues({
        type: 57,
        key: JSON.stringify({ access_token: ' ', account_id: 'a' }),
      }).key,
      [VALIDATION_MESSAGES.CODEX_CREDENTIAL]
    )
    assert.equal(issues({ type: 57, key: CODEX_KEY }).key, undefined)
    // Editing leaves the key empty to keep the stored credential.
    assert.equal(issues({ type: 57, key: '' }).key, undefined)
  })

  test('Codex and Vertex API Key mode do not support batch creation', () => {
    assert.deepEqual(
      issues({ type: 57, key: CODEX_KEY, multi_key_mode: 'batch' })
        .multi_key_mode,
      [VALIDATION_MESSAGES.CODEX_BATCH]
    )
    assert.deepEqual(
      issues({
        type: 41,
        other: 'us-central1',
        vertex_key_type: 'api_key',
        multi_key_mode: 'multi_to_single',
      }).multi_key_mode,
      [VALIDATION_MESSAGES.VERTEX_API_KEY_BATCH]
    )
    assert.equal(
      issues({
        type: 41,
        other: 'us-central1',
        vertex_key_type: 'json',
        multi_key_mode: 'batch',
        key: JSON.stringify([
          { type: 'service_account' },
          { type: 'service_account' },
        ]),
      }).multi_key_mode,
      undefined
    )
  })

  test('Vertex JSON mode needs a JSON object (or an array of them)', () => {
    const vertex = { type: 41, other: 'us-central1' }
    assert.deepEqual(issues({ ...vertex, key: 'not json' }).key, [
      VALIDATION_MESSAGES.VERTEX_JSON_KEY,
    ])
    assert.deepEqual(issues({ ...vertex, key: '[1, 2]' }).key, [
      VALIDATION_MESSAGES.VERTEX_JSON_KEY,
    ])
    assert.equal(
      issues({ ...vertex, key: '{"type":"service_account"}' }).key,
      undefined
    )
    assert.equal(issues({ ...vertex, key: '[{"a":1},{"b":2}]' }).key, undefined)
    assert.equal(
      issues({ ...vertex, vertex_key_type: 'api_key', key: 'AIza-plain' }).key,
      undefined
    )
  })

  test('model mapping must be an object of string values', () => {
    for (const value of ['[]', '{"a":1}', '{"a":{"b":"c"}}', '{bad', '"x"']) {
      assert.deepEqual(
        issues({ model_mapping: value }).model_mapping,
        [VALIDATION_MESSAGES.MODEL_MAPPING],
        value
      )
    }
    for (const value of ['', ' ', 'null', 'undefined', '{}', '{"a":"b"}']) {
      assert.equal(
        issues({ model_mapping: value }).model_mapping,
        undefined,
        value
      )
    }
  })

  test('status code mapping codes must be within 100–599', () => {
    assert.equal(isOptionalStatusCodeMapping('{"429":"503","500":502}'), true)
    assert.equal(isOptionalStatusCodeMapping('NULL'), true)
    for (const value of [
      '{"429":"600"}',
      '{"99":"200"}',
      '{"abc":"200"}',
      '{"429":true}',
      '[]',
      '{x',
    ]) {
      assert.deepEqual(
        issues({ status_code_mapping: value }).status_code_mapping,
        [VALIDATION_MESSAGES.STATUS_CODE_MAPPING],
        value
      )
    }
  })

  test('setting, param_override, header_override and settings must be JSON objects', () => {
    for (const field of [
      'setting',
      'param_override',
      'header_override',
      'settings',
    ] as const) {
      assert.deepEqual(
        issues({ [field]: '[1]' })[field],
        ['Invalid JSON format'],
        field
      )
      assert.deepEqual(
        issues({ [field]: '{oops' })[field],
        ['Invalid JSON format'],
        field
      )
      assert.equal(issues({ [field]: '{"a":1}' })[field], undefined, field)
      assert.equal(issues({ [field]: '' })[field], undefined, field)
      assert.equal(issues({ [field]: 'null' })[field], undefined, field)
    }
  })
})
