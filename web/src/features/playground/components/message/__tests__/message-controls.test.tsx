import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import assert from 'node:assert/strict'
import { afterEach, describe, test } from 'node:test'
import type { Message } from '../../../types'
import { MessageActions } from '../message-actions'
import { MessageVersionSwitcher } from '../message-version-switcher'

const answer: Message = {
  key: 'a1',
  from: 'assistant',
  status: 'complete',
  activeVersion: 1,
  versions: [
    { id: 'v1', content: 'First' },
    { id: 'v2', content: 'Second' },
  ],
}

afterEach(() => {
  cleanup()
})

describe('message controls touch and keyboard access', () => {
  test('version buttons are 44px on mobile and compact from md', () => {
    const switched: number[] = []
    render(
      <MessageVersionSwitcher
        message={answer}
        onSwitch={(_, index) => switched.push(index)}
      />
    )
    const previous = screen.getByRole('button', { name: 'Previous version' })
    const next = screen.getByRole('button', { name: 'Next version' })
    for (const button of [previous, next]) {
      assert.ok(button.className.includes('size-11'))
      assert.ok(button.className.includes('md:size-7'))
    }
    assert.ok(screen.getByText('2 / 2'))
    fireEvent.click(previous)
    assert.deepEqual(switched, [0])
  })

  test('hover-only actions also show while focus is inside the message', () => {
    const { container } = render(
      <MessageActions message={answer} onDelete={() => undefined} />
    )
    const desktopActions = container.querySelector('.md\\:flex')
    assert.ok(desktopActions)
    assert.ok(
      desktopActions.className.includes('group-focus-within:opacity-100')
    )
  })
})
