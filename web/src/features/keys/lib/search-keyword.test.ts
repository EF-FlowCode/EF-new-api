import assert from 'node:assert/strict'
import { describe, test } from 'node:test'
import { buildTokenSearchKeyword } from './search-keyword'

describe('token search keyword', () => {
  test('wraps a plain keyword so the backend does a contains match', () => {
    assert.deepEqual(buildTokenSearchKeyword('prod'), {
      keyword: '%prod%',
      wrapped: true,
      exact: 'prod',
    })
    assert.equal(buildTokenSearchKeyword('  my key  ').keyword, '%my key%')
  })

  test('keeps a keyword below the fuzzy minimum as an exact match', () => {
    assert.deepEqual(buildTokenSearchKeyword('a'), {
      keyword: 'a',
      wrapped: false,
      exact: 'a',
    })
  })

  test('counts bytes the way the backend does', () => {
    // 一个汉字 3 个字节，达到模糊匹配下限
    assert.equal(buildTokenSearchKeyword('测').keyword, '%测%')
    // `_` 和 `!` 在后端先被转义成两个字节
    assert.equal(buildTokenSearchKeyword('_').keyword, '%_%')
    assert.equal(buildTokenSearchKeyword('!').keyword, '%!%')
  })

  test('leaves a hand-written wildcard pattern untouched', () => {
    assert.deepEqual(buildTokenSearchKeyword('prod%'), {
      keyword: 'prod%',
      wrapped: false,
      exact: 'prod%',
    })
    assert.equal(buildTokenSearchKeyword('%a%b%').wrapped, false)
  })

  test('returns an empty keyword for blank input', () => {
    assert.deepEqual(buildTokenSearchKeyword('   '), {
      keyword: '',
      wrapped: false,
      exact: '',
    })
  })
})
