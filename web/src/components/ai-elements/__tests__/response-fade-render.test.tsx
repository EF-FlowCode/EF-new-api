/*
 * 移植自上游 web/src/components/ai-elements/__tests__/response-fade-render.test.tsx
 * （vitest + jsdom → eflow 的 bun test + happy-dom + node:test）。6 个场景与上游一致；
 * 上游用 vi.spyOn(performance, 'now') 固定时间，这里直接替换并在 afterEach 还原。
 */
import { cleanup, render, screen } from '@testing-library/react'
import assert from 'node:assert/strict'
import { afterEach, describe, test } from 'node:test'
import { Response } from '../response'
import {
  FADE_DURATION_MS,
  FADE_HYDRATION_THRESHOLD,
  FADE_STAGGER_MAX_MS,
} from '../response-fade'

const realNow = performance.now.bind(performance)

function mockNow(value: number) {
  Object.defineProperty(performance, 'now', {
    configurable: true,
    writable: true,
    value: () => value,
  })
}

function fadeNodes(): Element[] {
  return [...document.querySelectorAll('[data-stream-fade]')]
}

afterEach(() => {
  cleanup()
  Object.defineProperty(performance, 'now', {
    configurable: true,
    writable: true,
    value: realNow,
  })
})

describe('Response streaming fade', () => {
  test('wraps newly streamed words when final is false', () => {
    const { rerender } = render(<Response final={false}>Hello</Response>)

    assert.ok(fadeNodes().length > 0)
    assert.ok(screen.getByText('Hello'))

    rerender(<Response final={false}>Hello world</Response>)

    assert.ok(fadeNodes().some((node) => node.textContent === 'world'))
  })

  test('renders settled content with zero fade wrappers when final is true', () => {
    render(<Response final>Hello world</Response>)

    assert.equal(fadeNodes().length, 0)
    assert.ok(screen.getByText(/Hello world/))
  })

  test('does not fade inline code or fenced code blocks', () => {
    render(
      <Response final={false}>
        {['Use `code` and:', '', '```', 'block', '```'].join('\n')}
      </Response>
    )

    const fades = fadeNodes()
    const fadedText = fades.map((node) => node.textContent ?? '').join('')
    assert.equal(fadedText.includes('block'), false)
    assert.ok(
      fades.every((node) => {
        const text = node.textContent ?? ''
        return text.trim() !== 'code' && text.trim() !== 'block'
      })
    )
  })

  test('does not re-animate words after markdown restructuring around strong', () => {
    mockNow(1000)
    const { rerender } = render(<Response final={false}>**fin</Response>)
    assert.ok(fadeNodes().length > 0)

    mockNow(1000 + FADE_DURATION_MS + FADE_STAGGER_MAX_MS + 1)
    rerender(<Response final={false}>**final**</Response>)

    const strong = document.querySelector('strong')
    assert.ok(strong?.textContent?.includes('final'))

    assert.ok(
      fadeNodes().every((node) => !(node.textContent ?? '').includes('final'))
    )
  })

  test('suppresses fades on the first streaming render of hydrated content', () => {
    const hydrated = 'word '.repeat(FADE_HYDRATION_THRESHOLD)

    render(<Response final={false}>{hydrated}</Response>)

    assert.equal(fadeNodes().length, 0)
  })

  test('drops all fade wrappers once the stream settles', () => {
    const { rerender } = render(
      <Response final={false}>Streaming text</Response>
    )
    assert.ok(fadeNodes().length > 0)

    rerender(<Response final>Streaming text</Response>)
    assert.equal(fadeNodes().length, 0)
  })
})
