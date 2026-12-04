import assert from 'node:assert/strict'
import { describe, test } from 'node:test'
import { safeRedirectPath } from './safe-redirect'

const FALLBACK = '/dashboard'

describe('safeRedirectPath', () => {
  test('keeps same-site paths as they are', () => {
    for (const path of [
      '/',
      '/dashboard',
      '/dashboard?x=1',
      '/keys?page=2&filter=prod#top',
      '/chat/123',
      '/usage-logs/common?redirect=%2Fprofile',
      // 查询串里的地址只是参数值，跳转目标仍然是站内路径
      '/dashboard?next=https://example.com',
      '/文档',
    ]) {
      assert.equal(safeRedirectPath(path, FALLBACK), path)
    }
  })

  test('rejects absolute and scheme-relative URLs', () => {
    for (const target of [
      'https://evil',
      'http://evil.example/path',
      '//evil',
      '//evil.example/dashboard',
      '///evil',
      'javascript:alert(1)',
      'JavaScript:alert(1)',
      'data:text/html,<script>alert(1)</script>',
      'mailto:someone@example.com',
    ]) {
      assert.equal(safeRedirectPath(target, FALLBACK), FALLBACK, target)
    }
  })

  test('rejects backslashes, which browsers read as slashes', () => {
    for (const target of ['/\\evil', '\\\\evil', '/\\/evil', '/path\\evil']) {
      assert.equal(safeRedirectPath(target, FALLBACK), FALLBACK, target)
    }
  })

  test('rejects control characters, which browsers strip before resolving', () => {
    for (const target of [
      '/\t/evil',
      '/\n/evil',
      '/\r/evil',
      '\t//evil',
      '/dashboard\u0000',
      '/dashboard\u007f',
    ]) {
      assert.equal(
        safeRedirectPath(target, FALLBACK),
        FALLBACK,
        JSON.stringify(target)
      )
    }
  })

  test('rejects paths that do not start with a slash', () => {
    for (const target of ['dashboard', ' /dashboard', './dashboard', '?x=1']) {
      assert.equal(safeRedirectPath(target, FALLBACK), FALLBACK, target)
    }
  })

  test('falls back for empty and non-string values', () => {
    for (const target of [
      '',
      undefined,
      null,
      0,
      123,
      true,
      {},
      ['/dashboard'],
      { toString: () => '/dashboard' },
    ]) {
      assert.equal(safeRedirectPath(target, FALLBACK), FALLBACK)
    }
  })

  test('returns whatever fallback the caller passes', () => {
    assert.equal(safeRedirectPath('https://evil', '/sign-in'), '/sign-in')
  })
})
