/*
 * eflow: the value checks ported from upstream's channel form schema block the
 * save and take the user to the tab and field that hold the bad value.
 */
import { cleanup, fireEvent, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import assert from 'node:assert/strict'
import { afterEach, describe, test } from 'node:test'
import { VALIDATION_MESSAGES } from '../../../lib'
import type { Channel } from '../../../types'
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

function tab(name: string) {
  return screen.getByRole('tab', { name: new RegExp(`^${name}`) })
}

async function openEdit(channel: Channel) {
  const fake = installFakeApi({ channel })
  restore = fake.restore
  renderDrawer({ currentRow: channel })
  await screen.findByDisplayValue(channel.name)
  return fake
}

async function waitForSelected(name: string) {
  await waitFor(() =>
    assert.equal(tab(name).getAttribute('aria-selected'), 'true')
  )
}

async function waitForFocus(field: string) {
  await waitFor(() =>
    assert.equal(
      (document.activeElement as HTMLInputElement | null)?.name,
      field
    )
  )
}

describe('channel editor value checks', () => {
  test('a Codex key that is not the credential JSON jumps back to the key', async () => {
    const user = userEvent.setup()
    const fake = await openEdit(
      channelFixture({ id: 61, type: 57, name: 'codex', models: 'gpt-5' })
    )
    await user.type(
      document.querySelector('textarea[name="key"]') as HTMLTextAreaElement,
      'sk-plain'
    )
    await user.click(tab('Other Settings'))
    await user.click(screen.getByRole('button', { name: 'Update Channel' }))

    await waitForSelected('Connection & Models')
    await waitForFocus('key')
    assert.ok(screen.getByText(VALIDATION_MESSAGES.CODEX_CREDENTIAL))
    assert.equal(fake.writes.length, 0)
  })

  test('an Azure channel without an API version jumps to that field', async () => {
    const user = userEvent.setup()
    const fake = await openEdit(
      channelFixture({
        id: 62,
        type: 3,
        name: 'azure',
        base_url: 'https://res.openai.azure.com',
        other: '',
      })
    )
    await user.click(tab('Request & Response'))
    await user.click(screen.getByRole('button', { name: 'Update Channel' }))

    await waitForSelected('Connection & Models')
    await waitForFocus('other')
    assert.ok(screen.getByText(VALIDATION_MESSAGES.OTHER_REQUIRED))
    assert.equal(fake.writes.length, 0)
  })

  test('a stored header override that is not a JSON object jumps to the request tab', async () => {
    const user = userEvent.setup()
    const fake = await openEdit(
      channelFixture({ id: 63, name: 'headers', header_override: '["X-A"]' })
    )
    await user.click(screen.getByRole('button', { name: 'Update Channel' }))

    await waitForSelected('Request & Response')
    assert.ok(screen.getByText('Invalid JSON format'))
    assert.equal(fake.writes.length, 0)
  })

  test('a mapping value that is not a string jumps to the routing tab', async () => {
    const user = userEvent.setup()
    const fake = await openEdit(
      channelFixture({ id: 64, name: 'mapping', model_mapping: '{"a":1}' })
    )
    await user.click(screen.getByRole('button', { name: 'Update Channel' }))

    await waitForSelected('Routing & Mapping')
    assert.ok(screen.getByText(VALIDATION_MESSAGES.MODEL_MAPPING))
    assert.equal(fake.writes.length, 0)
  })

  test('an out-of-range number in a hidden tab reaches the schema check instead of blocking the submit natively', async () => {
    const user = userEvent.setup()
    const fake = await openEdit(
      channelFixture({ id: 65, name: 'native', models: 'gpt-4o' })
    )
    const form = document.getElementById('channel-form') as HTMLFormElement
    assert.equal(form.noValidate, true)

    await user.click(tab('Other Settings'))
    // The input has min={1}; the schema rejects negative ids.
    const userId = screen.getByLabelText('User ID') as HTMLInputElement
    assert.equal(userId.min, '1')
    fireEvent.change(userId, { target: { value: '-5' } })
    assert.equal(userId.value, '-5')
    await user.click(tab('Connection & Models'))
    assert.equal(userId.checkValidity(), false)
    await user.click(screen.getByRole('button', { name: 'Update Channel' }))

    await waitForSelected('Other Settings')
    assert.equal(userId.getAttribute('aria-invalid'), 'true')
    assert.equal(fake.writes.length, 0)
  })
})
