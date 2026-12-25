/*
 * eflow: ported from upstream floating-window/__tests__/floating-window.test.tsx
 * (0cde9d94f / db536ec8b) for bun test + node:assert, plus the eflow
 * containing-block conversion used inside a transformed Radix sheet.
 */
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import assert from 'node:assert/strict'
import { afterEach, describe, test } from 'node:test'
import { FloatingWindow } from './floating-window'

afterEach(() => {
  cleanup()
  window.localStorage.clear()
})

function renderWindow(props?: { storageKey?: string; onClose?: () => void }) {
  return render(
    <FloatingWindow
      title='Scratch pad'
      defaultPosition={{ x: 100, y: 20 }}
      defaultWidth={300}
      storageKey={props?.storageKey}
      onClose={props?.onClose ?? (() => undefined)}
      footer={<span>footer</span>}
    >
      <p>body</p>
    </FloatingWindow>
  )
}

function panel() {
  return screen.getByRole('complementary', { name: 'Scratch pad' })
}

function resizeHandle(direction: string) {
  const handle = document.querySelector<HTMLElement>(
    `[data-slot="floating-window-resize"][data-direction="${direction}"]`
  )
  if (!handle) throw new Error(`missing ${direction} resize handle`)
  return handle
}

function stored(key: string) {
  return JSON.parse(
    window.localStorage.getItem(`floating-window:${key}`) ?? '{}'
  )
}

describe('FloatingWindow', () => {
  test('renders fixed at the default position and follows a header drag, remembering where it was dropped', () => {
    renderWindow({ storageKey: 'scratch' })
    const window_ = panel()
    assert.equal(window_.style.position, 'fixed')
    assert.equal(window_.style.left, '100px')
    assert.equal(window_.style.top, '20px')
    assert.equal(window_.style.width, '300px')
    assert.ok(screen.getByText('body'))
    assert.ok(screen.getByText('footer'))

    const handle = screen.getByTitle('Drag to move')
    fireEvent.pointerDown(handle, {
      button: 0,
      pointerId: 1,
      clientX: 120,
      clientY: 40,
    })
    fireEvent.pointerMove(handle, { pointerId: 1, clientX: 220, clientY: 90 })
    fireEvent.pointerUp(handle, { pointerId: 1, clientX: 220, clientY: 90 })
    assert.equal(window_.style.left, '200px')
    assert.equal(window_.style.top, '70px')
    assert.deepEqual(stored('scratch'), {
      x: 200,
      y: 70,
      width: 300,
      collapsed: false,
    })
  })

  test('the visible resize hint leads to a bottom-right grip that grows both dimensions and persists them', () => {
    renderWindow({ storageKey: 'scratch' })
    const window_ = panel()
    const handle = resizeHandle('se')
    assert.ok(screen.getByText('Drag to resize'))
    assert.ok(handle.querySelector('svg'))
    assert.ok(handle.classList.contains('size-8'))
    assert.ok(handle.classList.contains('cursor-nwse-resize'))
    fireEvent.pointerDown(handle, {
      button: 0,
      pointerId: 3,
      clientX: 400,
      clientY: 300,
    })
    fireEvent.pointerMove(handle, { pointerId: 3, clientX: 450, clientY: 380 })
    fireEvent.pointerUp(handle, { pointerId: 3, clientX: 450, clientY: 380 })
    // happy-dom renders no height, so the vertical start is the minimum height.
    assert.equal(window_.style.width, '350px')
    assert.equal(window_.style.height, '280px')
    assert.deepEqual(stored('scratch'), {
      x: 100,
      y: 20,
      width: 350,
      height: 280,
      collapsed: false,
    })
  })

  test('dragging the left edge keeps the right edge in place and never shrinks below the minimum width', () => {
    renderWindow()
    const window_ = panel()
    const handle = resizeHandle('w')
    fireEvent.pointerDown(handle, {
      button: 0,
      pointerId: 4,
      clientX: 100,
      clientY: 200,
    })
    fireEvent.pointerMove(handle, { pointerId: 4, clientX: 60, clientY: 200 })
    assert.equal(window_.style.left, '60px')
    assert.equal(window_.style.width, '340px')

    fireEvent.pointerMove(handle, { pointerId: 4, clientX: 300, clientY: 200 })
    fireEvent.pointerUp(handle, { pointerId: 4, clientX: 300, clientY: 200 })
    assert.equal(window_.style.left, '120px')
    assert.equal(window_.style.width, '280px')
  })

  test('a stored size is restored and clamped to the viewport', () => {
    window.localStorage.setItem(
      'floating-window:scratch',
      JSON.stringify({ x: 10, y: 10, width: 5000, height: 120 })
    )
    renderWindow({ storageKey: 'scratch' })
    assert.equal(panel().style.width, `${window.innerWidth - 16}px`)
    assert.equal(panel().style.height, '200px')
  })

  test('a stored position outside the viewport is clamped back inside on mount', () => {
    window.localStorage.setItem(
      'floating-window:scratch',
      JSON.stringify({ x: 5000, y: -50 })
    )
    renderWindow({ storageKey: 'scratch' })
    assert.equal(panel().style.left, `${window.innerWidth - 300 - 8}px`)
    assert.equal(panel().style.top, '8px')
  })

  test('collapses to a pill that keeps the title and reopens, and the close control reports to the caller', async () => {
    const user = userEvent.setup()
    let closed = 0
    renderWindow({ onClose: () => (closed += 1), storageKey: 'scratch' })
    await user.click(screen.getByRole('button', { name: 'Collapse panel' }))
    assert.equal(
      screen.queryByRole('complementary', { name: 'Scratch pad' }),
      null
    )
    assert.ok(screen.getByText('Scratch pad'))
    assert.equal(screen.queryByText('body'), null)
    assert.equal(screen.queryByText('Drag to resize'), null)
    assert.equal(stored('scratch').collapsed, true)

    await user.click(screen.getByRole('button', { name: 'Expand panel' }))
    assert.ok(panel())
    assert.ok(screen.getByText('Drag to resize'))
    await user.click(screen.getByRole('button', { name: 'Close panel' }))
    assert.equal(closed, 1)
  })

  test('a collapsed window stays collapsed when reopened, and an expand request opens it', () => {
    window.localStorage.setItem(
      'floating-window:scratch',
      JSON.stringify({ x: 10, y: 10, collapsed: true })
    )
    const view = renderWindow({ storageKey: 'scratch' })
    assert.equal(
      screen.queryByRole('complementary', { name: 'Scratch pad' }),
      null
    )
    view.rerender(
      <FloatingWindow
        title='Scratch pad'
        defaultPosition={{ x: 100, y: 20 }}
        defaultWidth={300}
        storageKey='scratch'
        expandRequest={1}
        onClose={() => undefined}
      >
        <p>body</p>
      </FloatingWindow>
    )
    assert.ok(panel())
  })

  test('pressing a header button does not start a drag', () => {
    renderWindow()
    const close = screen.getByRole('button', { name: 'Close panel' })
    fireEvent.pointerDown(close, {
      button: 0,
      pointerId: 2,
      clientX: 380,
      clientY: 30,
    })
    fireEvent.pointerMove(screen.getByTitle('Drag to move'), {
      pointerId: 2,
      clientX: 100,
      clientY: 300,
    })
    assert.equal(panel().style.left, '100px')
    assert.equal(panel().style.top, '20px')
  })

  test('inside a transformed container the viewport position is converted to the containing block', () => {
    render(
      <div data-testid='sheet' style={{ transform: 'translateX(40px)' }}>
        <FloatingWindow
          title='Scratch pad'
          defaultPosition={{ x: 100, y: 20 }}
          defaultWidth={300}
          onClose={() => undefined}
        >
          <p>body</p>
        </FloatingWindow>
      </div>
    )
    const sheet = screen.getByTestId('sheet')
    sheet.getBoundingClientRect = () => new DOMRect(60, 5, 600, 700)
    // The offset is measured on mount and again when an animation ends.
    fireEvent.animationEnd(sheet)
    assert.equal(panel().style.left, '40px')
    assert.equal(panel().style.top, '15px')
  })
})
