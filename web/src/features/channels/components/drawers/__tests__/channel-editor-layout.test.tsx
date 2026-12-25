/*
 * eflow: the wide channel editor — a 6xl drawer whose connection tab puts the
 * connection cards and the models card into two columns (from lg).
 */
import { cleanup, screen } from '@testing-library/react'
import assert from 'node:assert/strict'
import { afterEach, test } from 'node:test'
import {
  channelFixture,
  installFakeApi,
  renderDrawer,
} from './channel-drawer-harness'

let restore: (() => void) | undefined

afterEach(() => {
  cleanup()
  restore?.()
  restore = undefined
})

function columnOf(title: string): Element {
  const heading = screen.getByText(title, { selector: 'h3' })
  const column = heading.closest('section')?.parentElement
  assert.ok(column, title)
  return column
}

test('connection cards on the left, models and groups on the right', async () => {
  const channel = channelFixture({ id: 91, name: 'layout' })
  const fake = installFakeApi({ channel })
  restore = fake.restore
  renderDrawer({ currentRow: channel })
  await screen.findByDisplayValue('layout')

  const left = columnOf('Basic Information')
  assert.equal(columnOf('API Access'), left)
  assert.equal(columnOf('Authentication'), left)
  const right = columnOf('Models & Groups')
  assert.notEqual(right, left)
  assert.equal(right.parentElement, left.parentElement)
  assert.match(left.parentElement?.className ?? '', /lg:grid-cols-2/)

  const sheet = screen.getByRole('dialog')
  assert.match(sheet.className, /sm:max-w-6xl/)
})
