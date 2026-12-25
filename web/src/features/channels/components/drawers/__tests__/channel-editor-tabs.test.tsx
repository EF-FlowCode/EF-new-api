/*
 * eflow: channel editor tabs — rendering per channel type, lazily mounted tabs
 * that keep their values, tab status marks, the jump to the tab of the first
 * invalid field (form schema and data-layer checks) and the load error state.
 */
import { cleanup, screen, waitFor } from '@testing-library/react'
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

function setup(
  channel?: Channel,
  options: { channelLoadFails?: boolean } = {}
) {
  const fake = installFakeApi({ channel, ...options })
  restore = fake.restore
  return fake
}

function tab(name: string) {
  return screen.getByRole('tab', { name: new RegExp(`^${name}`) })
}

async function openEdit(channel: Channel) {
  const fake = setup(channel)
  renderDrawer({ currentRow: channel })
  await screen.findByDisplayValue(channel.name)
  return fake
}

describe('channel editor tabs', () => {
  test('shows the four tabs and renders a tab only once it is visited', async () => {
    const user = userEvent.setup()
    await openEdit(channelFixture({ id: 31, name: 'tabs' }))

    for (const name of [
      'Connection & Models',
      'Routing & Mapping',
      'Request & Response',
      'Other Settings',
    ]) {
      assert.ok(tab(name))
    }
    assert.equal(
      tab('Connection & Models').getAttribute('aria-selected'),
      'true'
    )
    assert.equal(screen.queryByText('Routing Strategy'), null)
    assert.equal(screen.queryByText('Proxy Address'), null)

    await user.click(tab('Routing & Mapping'))
    assert.ok(screen.getByText('Routing Strategy'))
    await user.click(tab('Other Settings'))
    assert.ok(screen.getByText('Proxy Address'))
    // Visited tabs stay mounted, only hidden.
    assert.ok(screen.getByText('Routing Strategy', { selector: 'h3' }))
  })

  const typeCases: Array<[string, Channel, string]> = [
    [
      'Azure',
      channelFixture({ id: 41, type: 3, name: 'az' }),
      'Responses API Version',
    ],
    [
      'Custom',
      channelFixture({ id: 42, type: 8, name: 'cu' }),
      'Advanced Custom Routes',
    ],
    [
      'AWS',
      channelFixture({ id: 43, type: 33, name: 'aws' }),
      'AWS Key Format',
    ],
    [
      'Vertex',
      channelFixture({ id: 44, type: 41, name: 'vx' }),
      'Vertex AI Key Format',
    ],
    [
      'VolcEngine',
      channelFixture({ id: 45, type: 45, name: 'volc' }),
      'Select the API endpoint region',
    ],
    [
      'Codex',
      channelFixture({ id: 46, type: 57, name: 'cx' }),
      'Codex Authorization',
    ],
    [
      'OpenAI',
      channelFixture({ id: 47, type: 1, name: 'oa' }),
      'OpenAI Organization',
    ],
    [
      'Ali media',
      channelFixture({ id: 48, type: 1001, name: 'ali' }),
      'Base URL',
    ],
  ]
  for (const [label, channel, expected] of typeCases) {
    test(`connection tab shows the ${label} fields when editing`, async () => {
      await openEdit(channel)
      assert.ok(screen.getByText(expected))
      assert.ok(screen.getByText('Current key'))
    })
  }

  test('a new channel starts on the connection tab with the add mode and is incomplete', async () => {
    const user = userEvent.setup()
    setup()
    renderDrawer({})
    // New channels pick a provider first.
    await user.click(await screen.findByRole('option', { name: 'OpenAI #1' }))
    await screen.findByText('Add Mode')
    assert.ok(screen.getByText('OpenAI Organization'))
    assert.match(tab('Connection & Models').textContent ?? '', /Incomplete/)
  })

  test('values typed on different tabs are all saved', async () => {
    const user = userEvent.setup()
    const fake = await openEdit(channelFixture({ id: 32, name: 'before' }))

    const name = screen.getByDisplayValue('before')
    await user.clear(name)
    await user.type(name, 'after')
    await user.click(tab('Other Settings'))
    await user.type(
      document.querySelector('input[name="tag"]') as HTMLInputElement,
      'team-a'
    )
    await user.click(tab('Connection & Models'))
    assert.equal(screen.getByDisplayValue('after').getAttribute('name'), 'name')
    assert.match(tab('Other Settings').textContent ?? '', /Configured/)

    await user.click(screen.getByRole('button', { name: 'Update Channel' }))
    await waitFor(() => assert.equal(fake.writes.length, 1))
    const body = fake.writes[0].body as { name: string; tag: string }
    assert.equal(body.name, 'after')
    assert.equal(body.tag, 'team-a')
  })

  test('a schema error on another tab jumps back to it and focuses the field', async () => {
    const user = userEvent.setup()
    const fake = await openEdit(channelFixture({ id: 33, name: 'named' }))

    await user.clear(screen.getByDisplayValue('named'))
    await user.click(tab('Other Settings'))
    await user.click(screen.getByRole('button', { name: 'Update Channel' }))

    await waitFor(() =>
      assert.equal(
        tab('Connection & Models').getAttribute('aria-selected'),
        'true'
      )
    )
    await waitFor(() =>
      assert.equal(
        (document.activeElement as HTMLInputElement | null)?.name,
        'name'
      )
    )
    assert.match(tab('Connection & Models').textContent ?? '', /Has errors/)
    assert.equal(fake.writes.length, 0)
  })

  test('invalid status code mapping jumps to the request tab', async () => {
    const user = userEvent.setup()
    const fake = await openEdit(
      channelFixture({
        id: 34,
        name: 'scm',
        status_code_mapping: '{"abc":"500"}',
      })
    )
    await user.click(screen.getByRole('button', { name: 'Update Channel' }))
    await waitFor(() =>
      assert.equal(
        tab('Request & Response').getAttribute('aria-selected'),
        'true'
      )
    )
    assert.ok(screen.getByText('Status Code Mapping'))
    assert.equal(fake.writes.length, 0)
  })

  test('invalid model mapping jumps to the routing tab', async () => {
    const user = userEvent.setup()
    const fake = await openEdit(
      channelFixture({ id: 35, name: 'mm', model_mapping: '[1]' })
    )
    await user.click(screen.getByRole('button', { name: 'Update Channel' }))
    await waitFor(() =>
      assert.equal(
        tab('Routing & Mapping').getAttribute('aria-selected'),
        'true'
      )
    )
    assert.equal(fake.writes.length, 0)
  })

  test('the Ollama chat switch lives on the request tab', async () => {
    const user = userEvent.setup()
    await openEdit(channelFixture({ id: 36, type: 4, name: 'ol' }))
    assert.equal(
      screen.queryByText('Use OpenAI-compatible Ollama chat API'),
      null
    )
    await user.click(tab('Request & Response'))
    assert.ok(screen.getByText('Use OpenAI-compatible Ollama chat API'))
  })

  test('a channel that fails to load shows an error with retry instead of an empty form', async () => {
    const channel = channelFixture({ id: 37, name: 'broken' })
    setup(channel, { channelLoadFails: true })
    renderDrawer({ currentRow: channel })
    await screen.findByText('Failed to load channel')
    assert.ok(screen.getByRole('button', { name: 'Retry' }))
    assert.equal(screen.queryByRole('tab', { name: /^Connection/ }), null)
    assert.equal(
      (
        screen.getByRole('button', {
          name: 'Update Channel',
        }) as HTMLButtonElement
      ).disabled,
      true
    )
  })
})
