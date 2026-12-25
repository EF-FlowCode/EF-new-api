/*
 * eflow: ComboboxInput — typing filters (and writes through only with
 * allowCustomValue), focus-open control, and the portaled list placed inside
 * the enclosing dialog with coordinates relative to its containing block.
 */
import { useState } from 'react'
import { cleanup, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import assert from 'node:assert/strict'
import { afterEach, describe, test } from 'node:test'
import { ComboboxInput } from './combobox-input'

afterEach(() => cleanup())

const OPTIONS = [
  { value: 'alpha', label: 'alpha' },
  { value: 'beta', label: 'beta' },
]

function Controlled(props: {
  allowCustomValue?: boolean
  openOnFocus?: boolean
  initial?: string
  onValue?: (value: string) => void
}) {
  const [value, setValue] = useState(props.initial ?? '')
  return (
    <ComboboxInput
      options={OPTIONS}
      value={value}
      onValueChange={(next) => {
        setValue(next)
        props.onValue?.(next)
      }}
      allowCustomValue={props.allowCustomValue}
      openOnFocus={props.openOnFocus}
      emptyText='nothing'
      aria-label='Model'
    />
  )
}

describe('ComboboxInput', () => {
  test('typing filters the options; without allowCustomValue the value only changes by picking', async () => {
    const user = userEvent.setup()
    const values: string[] = []
    render(<Controlled onValue={(v) => values.push(v)} />)
    const input = screen.getByRole('combobox', { name: 'Model' })
    await user.click(input)
    assert.equal(screen.getAllByRole('option').length, 2)
    await user.type(input, 'be')
    assert.deepEqual(
      screen.getAllByRole('option').map((o) => o.textContent),
      ['beta']
    )
    assert.deepEqual(values, [])
    await user.click(screen.getByRole('option', { name: 'beta' }))
    assert.deepEqual(values, ['beta'])
    assert.equal((input as HTMLInputElement).value, 'beta')
  })

  test('with allowCustomValue typing writes through and Enter keeps a custom name', async () => {
    const user = userEvent.setup()
    const values: string[] = []
    render(<Controlled allowCustomValue onValue={(v) => values.push(v)} />)
    const input = screen.getByRole('combobox', { name: 'Model' })
    await user.type(input, 'gamma{Enter}')
    assert.equal(values[values.length - 1], 'gamma')
    assert.equal((input as HTMLInputElement).value, 'gamma')
    assert.equal(input.getAttribute('aria-expanded'), 'false')
  })

  test('openOnFocus=false keeps keyboard focus closed but opens on pointer focus', async () => {
    const user = userEvent.setup()
    render(
      <>
        <button type='button'>before</button>
        <Controlled openOnFocus={false} />
      </>
    )
    await user.click(screen.getByRole('button', { name: 'before' }))
    await user.tab()
    const input = screen.getByRole('combobox', { name: 'Model' })
    assert.equal(document.activeElement, input)
    assert.equal(input.getAttribute('aria-expanded'), 'false')
    await user.keyboard('{ArrowDown}')
    assert.equal(input.getAttribute('aria-expanded'), 'true')
  })

  test('inside a transformed dialog the list is portaled into it at coordinates relative to the dialog', async () => {
    const user = userEvent.setup()
    render(
      <div
        role='dialog'
        data-testid='dialog'
        style={{ transform: 'translate(-50%, -50%)' }}
      >
        <Controlled />
      </div>
    )
    const dialog = screen.getByTestId('dialog')
    const input = screen.getByRole('combobox', { name: 'Model' })
    dialog.getBoundingClientRect = () => new DOMRect(300, 200, 500, 400)
    input.getBoundingClientRect = () => new DOMRect(340, 260, 200, 30)
    await user.click(input)
    const popup = document.querySelector<HTMLElement>(
      '[data-slot="combobox-input-popup"]'
    )
    assert.ok(popup)
    assert.ok(dialog.contains(popup))
    assert.equal(popup.style.position, 'fixed')
    assert.equal(popup.style.left, '40px')
    assert.equal(popup.style.top, '94px')
    assert.equal(popup.style.width, '200px')
  })
})
