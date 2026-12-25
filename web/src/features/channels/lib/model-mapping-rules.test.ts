/*
 * eflow: ported from upstream lib/__tests__/model-mapping-rules.test.ts
 * (0cde9d94f), rewritten for node:test + node:assert.
 */
import assert from 'node:assert/strict'
import { describe, test } from 'node:test'
import {
  deriveModelMappingPairs,
  mergeModelMappingPairs,
} from './model-mapping-rules'

describe('deriveModelMappingPairs', () => {
  test('stripping one of several suffixes from upstream names yields request-to-upstream pairs and skips unchanged models', () => {
    assert.deepEqual(
      deriveModelMappingPairs(
        [' gpt-4o-all ', 'claude-sonnet-latest', 'o3', 'gpt-4o-all'],
        'upstream',
        { type: 'strip-suffix', values: '-all, -latest' }
      ),
      {
        pairs: [
          { from: 'gpt-4o', to: 'gpt-4o-all' },
          { from: 'claude-sonnet', to: 'claude-sonnet-latest' },
        ],
        unchanged: ['o3'],
        conflicts: [],
      }
    )
  })

  test('stripping a vendor prefix reports models that collapse onto the same request name', () => {
    assert.deepEqual(
      deriveModelMappingPairs(
        ['openai/gpt-4o', 'azure/gpt-4o', 'anthropic/claude'],
        'upstream',
        { type: 'strip-prefix', values: 'openai/,azure/, anthropic/' }
      ),
      {
        pairs: [
          { from: 'gpt-4o', to: 'openai/gpt-4o' },
          { from: 'claude', to: 'anthropic/claude' },
        ],
        unchanged: [],
        conflicts: ['azure/gpt-4o'],
      }
    )
  })

  test('request names derive upstream names by adding an affix or replacing text', () => {
    assert.deepEqual(
      deriveModelMappingPairs(['gemini-2.5-flash'], 'request', {
        type: 'add-suffix',
        value: '-all',
      }).pairs,
      [{ from: 'gemini-2.5-flash', to: 'gemini-2.5-flash-all' }]
    )
    assert.deepEqual(
      deriveModelMappingPairs(['gpt-4o'], 'request', {
        type: 'add-prefix',
        value: 'openai/',
      }).pairs,
      [{ from: 'gpt-4o', to: 'openai/gpt-4o' }]
    )
    assert.deepEqual(
      deriveModelMappingPairs(['claude-3.5-sonnet'], 'upstream', {
        type: 'replace',
        find: '.',
        replaceWith: '-',
      }).pairs,
      [{ from: 'claude-3-5-sonnet', to: 'claude-3.5-sonnet' }]
    )
  })

  test('an empty replace search or an affix that strips the whole name produces no pair', () => {
    assert.deepEqual(
      deriveModelMappingPairs(['gpt-4o'], 'request', {
        type: 'replace',
        find: '',
        replaceWith: 'x',
      }),
      { pairs: [], unchanged: ['gpt-4o'], conflicts: [] }
    )
    assert.deepEqual(
      deriveModelMappingPairs(['-all'], 'upstream', {
        type: 'strip-suffix',
        values: '-all',
      }),
      { pairs: [], unchanged: ['-all'], conflicts: [] }
    )
  })
})

describe('mergeModelMappingPairs', () => {
  test('appends new request names and updates existing ones in place', () => {
    assert.equal(
      mergeModelMappingPairs('{"gpt-4o":"old","o3":"o3-all"}', [
        { from: 'gpt-4o', to: 'gpt-4o-all' },
        { from: 'claude', to: 'claude-all' },
      ]),
      '{\n  "gpt-4o": "gpt-4o-all",\n  "o3": "o3-all",\n  "claude": "claude-all"\n}'
    )
  })

  test('starts from an empty document and returns an empty string when nothing remains', () => {
    assert.equal(
      mergeModelMappingPairs('  ', [{ from: 'a', to: 'b' }]),
      '{\n  "a": "b"\n}'
    )
    assert.equal(mergeModelMappingPairs('', []), '')
  })

  test('refuses to merge into invalid or non-object documents', () => {
    assert.equal(
      mergeModelMappingPairs('{not json', [{ from: 'a', to: 'b' }]),
      null
    )
    assert.equal(
      mergeModelMappingPairs('["a"]', [{ from: 'a', to: 'b' }]),
      null
    )
    assert.equal(
      mergeModelMappingPairs('{"a":1}', [{ from: 'a', to: 'b' }]),
      null
    )
  })
})
