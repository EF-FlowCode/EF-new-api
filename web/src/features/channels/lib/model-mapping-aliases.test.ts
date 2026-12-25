import assert from 'node:assert/strict'
import { describe, test } from 'node:test'
import {
  getModelMappingAliases,
  withRedirectHints,
} from './model-mapping-aliases'

describe('model mapping aliases', () => {
  test('maps request names to upstream names and upstream names to their first alias', () => {
    assert.deepEqual(
      getModelMappingAliases(
        '{" gpt-4o ":"gpt-4o-all","4o":"gpt-4o-all","o3":"o3-pro"}'
      ),
      {
        targetBySource: {
          'gpt-4o': 'gpt-4o-all',
          '4o': 'gpt-4o-all',
          o3: 'o3-pro',
        },
        aliasByTarget: { 'gpt-4o-all': 'gpt-4o', 'o3-pro': 'o3' },
      }
    )
  })

  test('incomplete pairs, non-string values and invalid mappings are ignored', () => {
    const empty = { targetBySource: {}, aliasByTarget: {} }
    assert.deepEqual(getModelMappingAliases('{"draft":"","":"x","n":1}'), empty)
    assert.deepEqual(getModelMappingAliases('{bad'), empty)
    assert.deepEqual(getModelMappingAliases('["a"]'), empty)
    assert.deepEqual(getModelMappingAliases(undefined), empty)
    // Keys that look like Object.prototype members are plain names here.
    assert.deepEqual(
      getModelMappingAliases('{"constructor":"toString"}').aliasByTarget,
      { toString: 'constructor' }
    )
    const proto = getModelMappingAliases('{"__proto__":"x"}').targetBySource
    assert.ok(Object.hasOwn(proto, '__proto__'))
    assert.equal(Object.getPrototypeOf(proto), Object.prototype)
  })

  test('only redirected options get a hint, formatted by the caller', () => {
    const { targetBySource } = getModelMappingAliases('{"gpt-4o":"gpt-4o-all"}')
    assert.deepEqual(
      withRedirectHints(
        [
          { value: 'gpt-4o', label: 'gpt-4o' },
          { value: 'o3', label: 'o3' },
          { value: 'toString', label: 'toString' },
        ],
        targetBySource,
        (target) => `Redirects to ${target}`
      ),
      [
        { value: 'gpt-4o', label: 'gpt-4o', hint: 'Redirects to gpt-4o-all' },
        { value: 'o3', label: 'o3' },
        { value: 'toString', label: 'toString' },
      ]
    )
  })
})
