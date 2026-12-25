/*
 * eflow: quick options under the drawer header. Each switch writes the real
 * form field (pass_through_body_enabled, the "*" rule of header_override,
 * auto_ban, upstream_model_update_check_enabled); turning passthrough on goes
 * through the drawer's single PassthroughWarningDialog, shared with the
 * Request Processing switch and the header passthrough template.
 */
import { cleanup, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import assert from 'node:assert/strict'
import { afterEach, describe, test } from 'node:test'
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

async function openEdit(channel: Channel) {
  const fake = installFakeApi({ channel })
  restore = fake.restore
  renderDrawer({ currentRow: channel })
  await screen.findByDisplayValue(channel.name)
  return fake
}

function quick(name: string) {
  return within(screen.getByRole('group', { name: 'Quick options' })).getByRole(
    'switch',
    { name }
  )
}

function isChecked(element: HTMLElement) {
  return element.getAttribute('aria-checked') === 'true'
}

async function warningDialog(title: string) {
  const heading = await screen.findByText(title)
  const dialog = heading.closest('[role="alertdialog"]') as HTMLElement
  assert.ok(dialog, 'warning dialog')
  return dialog
}

type SavedBody = {
  setting: string
  settings: string
  header_override: string
  auto_ban: number
}

async function save(
  user: ReturnType<typeof userEvent.setup>,
  fake: { writes: { body: unknown }[] }
) {
  await user.click(screen.getByRole('button', { name: 'Update Channel' }))
  await waitFor(() => assert.equal(fake.writes.length, 1))
  return fake.writes[0].body as SavedBody
}

describe('channel quick options', () => {
  test('stream switches default off and save independently', async () => {
    const user = userEvent.setup()
    const fake = await openEdit(channelFixture({ id: 83, name: 'streams' }))
    const waive = quick('Waive charges for empty streams')
    const strict = quick('Require stream end event')
    assert.equal(isChecked(waive), false)
    assert.equal(isChecked(strict), false)
    await user.click(waive)
    const setting = JSON.parse((await save(user, fake)).setting)
    assert.equal(setting.no_charge_empty_failure, true)
    assert.equal(setting.strict_stream_terminal, false)
  })

  test('reads saved stream options from setting', async () => {
    await openEdit(
      channelFixture({
        id: 84,
        name: 'existing streams',
        setting: JSON.stringify({
          no_charge_empty_failure: true,
          strict_stream_terminal: true,
        }),
      })
    )
    assert.equal(isChecked(quick('Waive charges for empty streams')), true)
    assert.equal(isChecked(quick('Require stream end event')), true)
  })

  test('reflect the saved channel values', async () => {
    await openEdit(
      channelFixture({
        id: 71,
        name: 'reflect',
        auto_ban: 0,
        header_override: '{"*": true, "X-Foo": "bar"}',
        setting: JSON.stringify({ pass_through_body_enabled: true }),
      })
    )
    assert.equal(isChecked(quick('Pass Through Body')), true)
    assert.equal(isChecked(quick('Pass Through Request Headers')), true)
    assert.equal(isChecked(quick('Auto-disable channel')), false)
    assert.equal(isChecked(quick('Detect model updates')), false)
  })

  test('body passthrough asks first; declining keeps it off', async () => {
    const user = userEvent.setup()
    const fake = await openEdit(channelFixture({ id: 72, name: 'decline' }))
    await user.click(quick('Pass Through Body'))
    const dialog = await warningDialog('Enable request body passthrough?')
    await user.click(within(dialog).getByRole('button', { name: 'Cancel' }))
    await waitFor(() =>
      assert.equal(screen.queryByText('Enable request body passthrough?'), null)
    )
    assert.equal(isChecked(quick('Pass Through Body')), false)
    const body = await save(user, fake)
    assert.equal(JSON.parse(body.setting).pass_through_body_enabled, false)
  })

  test('body passthrough confirmed in the header is the same field as the request tab switch', async () => {
    const user = userEvent.setup()
    const fake = await openEdit(channelFixture({ id: 73, name: 'confirm' }))
    await user.click(quick('Pass Through Body'))
    const dialog = await warningDialog('Enable request body passthrough?')
    await user.click(
      within(dialog).getByRole('button', { name: 'Enable passthrough' })
    )
    await waitFor(() =>
      assert.equal(isChecked(quick('Pass Through Body')), true)
    )

    await user.click(screen.getByRole('tab', { name: /^Request & Response/ }))
    const processing = screen
      .getAllByRole('switch', { name: 'Pass Through Body' })
      .find((s) => !s.closest('[role="group"]'))
    assert.ok(processing)
    assert.equal(isChecked(processing), true)

    // Switching off (from the request tab) never asks and updates the header.
    await user.click(processing)
    assert.equal(screen.queryByText('Enable request body passthrough?'), null)
    assert.equal(isChecked(quick('Pass Through Body')), false)

    // Turning it on from the request tab uses the same dialog.
    await user.click(processing)
    const again = await warningDialog('Enable request body passthrough?')
    await user.click(
      within(again).getByRole('button', { name: 'Enable passthrough' })
    )
    await waitFor(() =>
      assert.equal(isChecked(quick('Pass Through Body')), true)
    )

    const body = await save(user, fake)
    assert.equal(JSON.parse(body.setting).pass_through_body_enabled, true)
  })

  test('header passthrough merges the "*" rule into the overrides and removes it without asking', async () => {
    const user = userEvent.setup()
    const fake = await openEdit(
      channelFixture({
        id: 74,
        name: 'headers',
        header_override: '{"X-Foo": "bar"}',
      })
    )
    const toggle = quick('Pass Through Request Headers')
    assert.equal(isChecked(toggle), false)
    await user.click(toggle)
    const dialog = await warningDialog('Enable request header passthrough?')
    await user.click(
      within(dialog).getByRole('button', { name: 'Enable passthrough' })
    )
    await waitFor(() =>
      assert.equal(isChecked(quick('Pass Through Request Headers')), true)
    )

    const body = await save(user, fake)
    assert.deepEqual(JSON.parse(body.header_override), {
      '*': true,
      'X-Foo': 'bar',
    })
  })

  test('turning header passthrough off removes only the "*" rule', async () => {
    const user = userEvent.setup()
    const fake = await openEdit(
      channelFixture({
        id: 75,
        name: 'headers-off',
        header_override: '{"*": true}',
      })
    )
    await user.click(quick('Pass Through Request Headers'))
    assert.equal(screen.queryByText('Enable request header passthrough?'), null)
    assert.equal(isChecked(quick('Pass Through Request Headers')), false)
    const body = await save(user, fake)
    assert.equal(body.header_override, '')
  })

  test('invalid header override JSON disables the header switch and explains why', async () => {
    await openEdit(
      channelFixture({
        id: 76,
        name: 'bad-json',
        header_override: '{"*": tru',
      })
    )
    const toggle = quick('Pass Through Request Headers')
    assert.equal((toggle as HTMLButtonElement).disabled, true)
    assert.equal(isChecked(toggle), false)
    assert.equal(
      toggle.closest('[title]')?.getAttribute('title'),
      'Fix the Request Header Override JSON first'
    )
  })

  test('the header passthrough template asks for the same confirmation', async () => {
    const user = userEvent.setup()
    await openEdit(channelFixture({ id: 77, name: 'template' }))
    await user.click(screen.getByRole('tab', { name: /^Request & Response/ }))
    await user.click(
      screen.getByRole('button', { name: 'Passthrough Template' })
    )
    const dialog = await warningDialog('Enable request header passthrough?')
    await user.click(
      within(dialog).getByRole('button', { name: 'Enable passthrough' })
    )
    await waitFor(() =>
      assert.equal(isChecked(quick('Pass Through Request Headers')), true)
    )
  })

  test('auto-disable and model update detection write their fields', async () => {
    const user = userEvent.setup()
    const fake = await openEdit(channelFixture({ id: 78, name: 'flags' }))
    assert.equal(isChecked(quick('Auto-disable channel')), true)
    await user.click(quick('Auto-disable channel'))
    await user.click(quick('Detect model updates'))
    const body = await save(user, fake)
    assert.equal(body.auto_ban, 0)
    assert.equal(
      JSON.parse(body.settings).upstream_model_update_check_enabled,
      true
    )
  })

  test('model update detection is only offered for model-fetchable types', async () => {
    await openEdit(channelFixture({ id: 79, type: 3, name: 'azure' }))
    const group = screen.getByRole('group', { name: 'Quick options' })
    assert.equal(
      within(group).queryByRole('switch', { name: 'Detect model updates' }),
      null
    )
    assert.ok(
      within(group).getByRole('switch', { name: 'Auto-disable channel' })
    )
  })

  test('quick options are hidden while the provider picker is open', async () => {
    const user = userEvent.setup()
    await openEdit(channelFixture({ id: 80, name: 'picker' }))
    await user.click(
      screen.getByRole('button', { name: 'Change provider: OpenAI' })
    )
    assert.equal(screen.queryByRole('group', { name: 'Quick options' }), null)
  })
})
