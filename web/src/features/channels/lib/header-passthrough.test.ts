// Ported from upstream lib/__tests__/header-passthrough.test.ts (vitest → node:test).
import assert from 'node:assert/strict'
import { describe, test } from 'node:test'
import {
  getHeaderPassthroughState,
  setHeaderPassthrough,
} from './header-passthrough'

describe('getHeaderPassthroughState', () => {
  const cases: Array<[string, string | undefined, string]> = [
    ['undefined', undefined, 'disabled'],
    ['empty string', '', 'disabled'],
    ['whitespace only', '  \n', 'disabled'],
    ['empty object', '{}', 'disabled'],
    ['object without wildcard', '{"X-Foo":"bar"}', 'disabled'],
    ['regex rule only', '{"re:^X-Trace-.*$": true}', 'disabled'],
    ['wildcard with boolean value', '{"*": true}', 'enabled'],
    ['wildcard with empty string value', '{"*": ""}', 'enabled'],
    ['padded wildcard key', '{" * ": true}', 'enabled'],
    ['wildcard among other rules', '{"X-Foo":"bar","*":true}', 'enabled'],
    ['invalid JSON', '{"*": tru', 'invalid'],
    ['JSON array', '["*"]', 'invalid'],
    ['JSON string', '"*"', 'invalid'],
  ]
  for (const [label, headerOverride, expected] of cases) {
    test(`reports ${label} as ${expected}`, () => {
      assert.equal(getHeaderPassthroughState(headerOverride), expected)
    })
  }
})

describe('setHeaderPassthrough', () => {
  test('enabling on an empty field writes the wildcard rule alone', () => {
    assert.deepEqual(JSON.parse(setHeaderPassthrough('', true)), { '*': true })
    assert.deepEqual(JSON.parse(setHeaderPassthrough(undefined, true)), {
      '*': true,
    })
  })

  test('enabling keeps existing overrides and lists the wildcard first', () => {
    const next = setHeaderPassthrough(
      '{"Authorization":"Bearer {api_key}","X-Foo":"{client_header:X-Foo}"}',
      true
    )
    assert.deepEqual(JSON.parse(next), {
      '*': true,
      Authorization: 'Bearer {api_key}',
      'X-Foo': '{client_header:X-Foo}',
    })
    assert.equal(Object.keys(JSON.parse(next))[0], '*')
  })

  test('enabling when already enabled normalizes a padded key to "*"', () => {
    assert.deepEqual(JSON.parse(setHeaderPassthrough('{" * ": ""}', true)), {
      '*': true,
    })
  })

  test('disabling removes only the wildcard rule and keeps other entries', () => {
    const next = setHeaderPassthrough(
      '{"*": true, "re:^X-Trace-.*$": true, "X-Foo": "bar"}',
      false
    )
    assert.deepEqual(JSON.parse(next), {
      're:^X-Trace-.*$': true,
      'X-Foo': 'bar',
    })
  })

  test('disabling the last rule clears the field to an empty string', () => {
    assert.equal(setHeaderPassthrough('{"*": true}', false), '')
    assert.equal(setHeaderPassthrough('', false), '')
  })

  test('invalid JSON is returned unchanged in both directions', () => {
    assert.equal(setHeaderPassthrough('{"*": tru', true), '{"*": tru')
    assert.equal(setHeaderPassthrough('{"*": tru', false), '{"*": tru')
  })

  test('output is pretty-printed with two-space indentation', () => {
    assert.equal(setHeaderPassthrough('', true), '{\n  "*": true\n}')
  })
})
