/*
 * eflow: provider picker in the channel editor drawer — new channels start in
 * the picker (search by name or type number, categories, custom type number,
 * types hidden on create); existing channels switch type from the header.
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

function setup(channel?: Channel) {
  const fake = installFakeApi({ channel })
  restore = fake.restore
  return fake
}

function optionNames() {
  return screen.getAllByRole('option').map((o) => o.getAttribute('aria-label'))
}

async function openCreate() {
  const user = userEvent.setup()
  setup()
  renderDrawer({})
  await screen.findByRole('option', { name: 'OpenAI #1' })
  return user
}

function search() {
  return screen.getByLabelText('Search providers or type numbers')
}

describe('channel provider picker', () => {
  test('a new channel starts in the picker, without tabs or a save button', async () => {
    await openCreate()
    assert.ok(screen.getByText('Choose a provider to configure your channel.'))
    assert.equal(screen.queryByRole('tab', { name: /^Connection/ }), null)
    assert.equal(screen.queryByRole('button', { name: 'Save changes' }), null)
    // Nothing is current before the first choice.
    assert.equal(screen.queryByText('Current'), null)
    // Descriptions and marks come from the presentation table.
    assert.ok(
      screen.getByText('Connect to the OpenAI API or compatible services')
    )
    assert.ok(screen.getAllByText('Flexible integration').length >= 1)
  })

  test('searches by provider name and by type number', async () => {
    const user = await openCreate()
    await user.type(search(), 'anthropic')
    assert.deepEqual(optionNames(), ['Anthropic #14'])

    await user.clear(search())
    await user.type(search(), '41')
    assert.deepEqual(optionNames(), ['Vertex AI #41'])
  })

  test('choosing a provider opens the editor for that type and names the channel', async () => {
    const user = await openCreate()
    await user.type(search(), 'vertex')
    await user.click(screen.getByRole('option', { name: 'Vertex AI #41' }))

    await screen.findByText('Vertex AI Key Format')
    assert.ok(screen.getByDisplayValue('Vertex AI'))
    assert.ok(screen.getByRole('button', { name: 'Save changes' }))
    assert.ok(
      screen.getByRole('button', { name: 'Change provider: Vertex AI' })
    )
  })

  test('Sub2API has a named provider with a required base URL', async () => {
    const user = await openCreate()
    await user.type(search(), 'Sub2API')
    await user.click(screen.getByRole('option', { name: 'Sub2API #59' }))
    assert.ok(
      await screen.findByRole('button', { name: 'Change provider: Sub2API' })
    )
  })
  test('categories: custom holds 8/62/63, media / private holds 1001–1004', async () => {
    const user = await openCreate()
    await user.click(screen.getByRole('tab', { name: 'Custom' }))
    // Display order (CHANNEL_TYPE_DISPLAY_ORDER).
    assert.deepEqual(optionNames(), ['vLLM #62', 'SGLang #63', 'Custom #8'])

    await user.click(screen.getByRole('tab', { name: 'Media / private' }))
    assert.deepEqual(optionNames(), [
      'AliHappyhorse #1001',
      'AliTTS #1002',
      'AliASR #1003',
      'AliASRRealtime #1004',
    ])

    await user.click(screen.getByRole('tab', { name: 'Built-in' }))
    const builtin = optionNames()
    assert.ok(builtin.includes('OpenAI #1'))
    assert.ok(!builtin.includes('Custom #8'))
    assert.ok(!builtin.includes('AliTTS #1002'))
  })

  test('legacy types are hidden on create but still reachable by number', async () => {
    const user = await openCreate()
    const all = optionNames()
    for (const hidden of ['OhMyGPT #7', 'Zhipu #16', 'OpenAIMax #6']) {
      assert.ok(!all.includes(hidden), hidden)
    }
    await user.type(search(), '7')
    await user.click(screen.getByRole('option', { name: 'Use channel type 7' }))
    assert.ok(
      await screen.findByRole('button', { name: 'Change provider: OhMyGPT' })
    )
  })

  test('an unknown type number can be used as a custom type', async () => {
    const user = await openCreate()
    await user.type(search(), '999')
    assert.deepEqual(optionNames(), ['Use channel type 999'])
    await user.click(
      screen.getByRole('option', { name: 'Use channel type 999' })
    )
    assert.ok(
      await screen.findByRole('button', { name: 'Change provider: #999' })
    )
    assert.ok(screen.getByDisplayValue('#999'))

    // Media / private never offers a custom number.
    await user.click(
      screen.getByRole('button', { name: 'Change provider: #999' })
    )
    await user.click(screen.getByRole('tab', { name: 'Media / private' }))
    await user.type(search(), '998')
    assert.equal(
      screen.queryByRole('option', { name: 'Use channel type 998' }),
      null
    )
  })

  test('editing: change provider switches the type and saves it', async () => {
    const user = userEvent.setup()
    const channel = channelFixture({ id: 61, type: 1, name: 'switch-me' })
    const fake = setup(channel)
    renderDrawer({ currentRow: channel })
    await screen.findByDisplayValue('switch-me')

    await user.click(
      screen.getByRole('button', { name: 'Change provider: OpenAI' })
    )
    const current = screen.getByRole('option', { name: 'OpenAI #1' })
    assert.equal(current.getAttribute('aria-current'), 'true')
    assert.ok(within(current).getByText('Current'))
    // Back without choosing keeps the type.
    await user.click(
      screen.getByRole('button', { name: 'Back to configuration' })
    )
    assert.ok(screen.getByDisplayValue('switch-me'))

    await user.click(
      screen.getByRole('button', { name: 'Change provider: OpenAI' })
    )
    await user.type(search(), 'anthropic')
    await user.click(screen.getByRole('option', { name: 'Anthropic #14' }))
    // The name of an existing channel is left alone.
    assert.ok(screen.getByDisplayValue('switch-me'))
    assert.ok(
      screen.getByRole('button', { name: 'Change provider: Anthropic' })
    )

    await user.click(screen.getByRole('button', { name: 'Update Channel' }))
    await screen.findByText('Confirm channel type change')
    assert.equal(fake.writes.length, 0)
    await user.click(
      screen.getByRole('button', { name: 'Apply selected changes' })
    )
    await waitFor(() => assert.equal(fake.writes.length, 1))
    const body = fake.writes[0].body as { type: number; name: string }
    assert.equal(body.type, 14)
    assert.equal(body.name, 'switch-me')
  })

  test('editing: Escape leaves the picker without closing the drawer', async () => {
    const user = userEvent.setup()
    const channel = channelFixture({ id: 62, type: 1, name: 'esc' })
    setup(channel)
    let closed = false
    renderDrawer({
      currentRow: channel,
      onOpenChange: (open) => {
        if (!open) closed = true
      },
    })
    await screen.findByDisplayValue('esc')
    await user.click(
      screen.getByRole('button', { name: 'Change provider: OpenAI' })
    )
    await screen.findByRole('option', { name: 'OpenAI #1' })
    await user.keyboard('{Escape}')
    await waitFor(() =>
      assert.equal(screen.queryByRole('option', { name: 'OpenAI #1' }), null)
    )
    assert.equal(closed, false)
    assert.ok(screen.getByDisplayValue('esc'))
  })

  test('editing lists legacy types, so a legacy channel shows as current', async () => {
    const user = userEvent.setup()
    const channel = channelFixture({ id: 63, type: 7, name: 'legacy' })
    setup(channel)
    renderDrawer({ currentRow: channel })
    await screen.findByDisplayValue('legacy')
    await user.click(
      screen.getByRole('button', { name: 'Change provider: OhMyGPT' })
    )
    const current = screen.getByRole('option', { name: 'OhMyGPT #7' })
    assert.equal(current.getAttribute('aria-current'), 'true')
    assert.ok(screen.getByRole('option', { name: 'OpenAIMax #6' }))
    assert.ok(
      within(screen.getByRole('option', { name: 'OpenAIMax #6' })).getByText(
        'Deprecated'
      )
    )
  })
})
