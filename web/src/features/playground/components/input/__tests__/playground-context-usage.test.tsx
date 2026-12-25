import { cleanup, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import assert from 'node:assert/strict'
import { afterEach, describe, test } from 'node:test'
import type { Message } from '../../../types'
import { PlaygroundContextUsage } from '../playground-context-usage'

function conversation(count: number): Message[] {
  return Array.from({ length: count }, (_, index) => ({
    key: `m${index}`,
    from: index % 2 === 0 ? 'user' : 'assistant',
    versions: [{ id: `v${index}`, content: 'abcd'.repeat(10) }],
  }))
}

afterEach(() => {
  cleanup()
})

describe('PlaygroundContextUsage in the input footer', () => {
  test('is rendered even without messages so the input card does not jump', () => {
    render(
      <PlaygroundContextUsage
        messages={[]}
        onTrim={() => undefined}
        systemPrompt=''
      />
    )
    const chip = screen.getByRole('button', { name: 'Context usage' })
    assert.equal(chip.textContent, '≈0')
  })

  test('opens details and trims after confirmation', async () => {
    const user = userEvent.setup()
    const trimmed: Message[][] = []
    render(
      <PlaygroundContextUsage
        messages={conversation(12)}
        onTrim={(next) => trimmed.push(next)}
        systemPrompt=''
      />
    )

    await user.click(screen.getByRole('button', { name: 'Context usage' }))
    assert.ok(await screen.findByText('12 messages'))
    await user.click(screen.getByRole('button', { name: 'Trim' }))
    assert.ok(await screen.findByText('Trim conversation?'))
    const confirmButtons = screen.getAllByRole('button', { name: 'Trim' })
    await user.click(confirmButtons[confirmButtons.length - 1])

    assert.equal(trimmed.length, 1)
    assert.equal(trimmed[0].length, 10)
  })
})
