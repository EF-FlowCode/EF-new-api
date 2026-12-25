import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import assert from 'node:assert/strict'
import { afterEach, describe, test } from 'node:test'
import type { Session } from '../../../types'
import { PlaygroundSessionSidebar } from '../playground-session-sidebar'

const sessions: Session[] = [
  {
    id: 's1',
    title: 'First chat',
    createdAt: 1,
    updatedAt: 1,
    messages: [],
  },
]

function renderSidebar(collapsed: boolean, onExpand = () => undefined) {
  return render(
    <PlaygroundSessionSidebar
      activeSessionId='s1'
      collapsed={collapsed}
      onCollapse={() => undefined}
      onCreate={() => undefined}
      onDelete={() => undefined}
      onExpand={onExpand}
      onRename={() => undefined}
      onSwitch={() => undefined}
      sessions={sessions}
    />
  )
}

afterEach(() => {
  cleanup()
})

describe('PlaygroundSessionSidebar breakpoints', () => {
  test('the full list only takes page width from xl; md to xl shows the icon strip', () => {
    const { container } = renderSidebar(false)
    const [strip, full] = [...container.querySelectorAll('aside')]

    assert.ok(strip.className.includes('md:flex'))
    assert.ok(strip.className.includes('xl:hidden'))
    assert.ok(full.className.includes('xl:flex'))
    assert.ok(!full.className.includes('md:flex'))
    assert.ok(screen.getByText('First chat'))
  })

  test('a collapsed sidebar is the icon strip at every width and expands on request', () => {
    let expanded = 0
    const { container } = renderSidebar(true, () => {
      expanded++
    })
    const asides = container.querySelectorAll('aside')

    assert.equal(asides.length, 1)
    assert.ok(!asides[0].className.includes('xl:hidden'))
    fireEvent.click(screen.getByRole('button', { name: 'Show conversations' }))
    assert.equal(expanded, 1)
  })
})
