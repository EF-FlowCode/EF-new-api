/*
 * eflow: ported from upstream hooks/__tests__/use-redirect-panel-placement.test.tsx
 * (0cde9d94f) for bun test + node:assert.
 */
import { cleanup, renderHook } from '@testing-library/react'
import assert from 'node:assert/strict'
import { afterEach, describe, test } from 'node:test'
import { useRedirectPanelPlacement } from './use-redirect-panel-placement'

const DEFAULT_WIDTH = window.innerWidth

function setViewportWidth(width: number) {
  Object.defineProperty(window, 'innerWidth', {
    configurable: true,
    writable: true,
    value: width,
  })
}

function mockSheet(rect: { left: number; right: number }, innerWidth: number) {
  setViewportWidth(innerWidth)
  const anchor = document.createElement('div')
  anchor.dataset.slot = 'sheet-content'
  document.body.append(anchor)
  anchor.getBoundingClientRect = () =>
    new DOMRect(rect.left, 0, rect.right - rect.left, 800)
  return { current: anchor }
}

afterEach(() => {
  cleanup()
  document.body.innerHTML = ''
  setViewportWidth(DEFAULT_WIDTH)
})

describe('useRedirectPanelPlacement', () => {
  test('a left-hand sheet starts the window in the free space on its right', () => {
    const ref = mockSheet({ left: 0, right: 900 }, 1920)
    const { result } = renderHook(() =>
      useRedirectPanelPlacement(ref, true, 'left')
    )
    assert.deepEqual(result.current, { x: 916, y: 16, width: 420 })
  })

  test('a right-hand sheet starts the window on its left, overlapping the sheet when the viewport has no room beside it', () => {
    const roomy = mockSheet({ left: 1000, right: 1920 }, 1920)
    assert.deepEqual(
      renderHook(() => useRedirectPanelPlacement(roomy, true, 'right')).result
        .current,
      { x: 564, y: 16, width: 420 }
    )
    const cramped = mockSheet({ left: 100, right: 1296 }, 1296)
    assert.deepEqual(
      renderHook(() => useRedirectPanelPlacement(cramped, true, 'right')).result
        .current,
      { x: 16, y: 16, width: 420 }
    )
  })

  test('an element inside the sheet anchors to the sheet itself', () => {
    const sheet = mockSheet({ left: 1000, right: 1920 }, 1920)
    const inner = document.createElement('form')
    sheet.current.append(inner)
    const innerRef = { current: inner }
    assert.deepEqual(
      renderHook(() => useRedirectPanelPlacement(innerRef, true, 'right'))
        .result.current,
      { x: 564, y: 16, width: 420 }
    )
  })

  test('there is no placement on narrow viewports or while disabled', () => {
    const narrow = mockSheet({ left: 0, right: 700 }, 1200)
    assert.equal(
      renderHook(() => useRedirectPanelPlacement(narrow, true, 'left')).result
        .current,
      null
    )
    const disabled = mockSheet({ left: 0, right: 900 }, 1920)
    assert.equal(
      renderHook(() => useRedirectPanelPlacement(disabled, false, 'left'))
        .result.current,
      null
    )
  })
})
