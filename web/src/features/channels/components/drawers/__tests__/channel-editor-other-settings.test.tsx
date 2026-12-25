/*
 * eflow: the "Other Settings" tab of the channel editor — task content
 * download settings (setting.content_host / content_connections) and the
 * read-only task plugin production binding.
 */
import { cleanup, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import assert from 'node:assert/strict'
import { afterEach, describe, test } from 'node:test'
import { useAuthStore } from '@/stores/auth-store'
import { CONTENT_DOWNLOAD_MESSAGES } from '../../../lib'
import { TASK_PLUGIN_PRODUCTION_BINDINGS_PATH } from '../../../lib/task-plugin-bindings'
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
  useAuthStore.getState().auth.setUser(null)
})

function tab(name: string) {
  return screen.getByRole('tab', { name: new RegExp(`^${name}`) })
}

async function openOtherTab(
  channel: Channel,
  routes?: Parameters<typeof installFakeApi>[0]['routes']
) {
  const user = userEvent.setup()
  const fake = installFakeApi({ channel, routes })
  restore = fake.restore
  renderDrawer({ currentRow: channel })
  await screen.findByDisplayValue(channel.name)
  await user.click(tab('Other Settings'))
  return { user, fake }
}

function input(name: string) {
  return document.querySelector(`input[name="${name}"]`) as HTMLInputElement
}

function savedSetting(fake: { writes: Array<{ body: unknown }> }) {
  return JSON.parse((fake.writes[0].body as { setting: string }).setting)
}

const seedance = channelFixture({
  id: 71,
  type: 54,
  name: 'seedance',
  models: 'doubao-seedance',
  setting: JSON.stringify({
    content_host: 'https://203.0.113.10:8443',
    content_connections: 1,
    backend_only_key: 'keep',
  }),
})

describe('task content download settings', () => {
  test('shows the stored values and saves edits into setting', async () => {
    const { user, fake } = await openOtherTab(seedance)
    assert.ok(screen.getByText('Task content download'))
    assert.equal(input('content_host').value, 'https://203.0.113.10:8443')
    assert.equal(input('content_connections').value, '1')

    await user.clear(input('content_host'))
    await user.type(input('content_host'), 'https://cdn.example.com')
    await user.clear(input('content_connections'))
    await user.type(input('content_connections'), '4')
    await user.click(screen.getByRole('button', { name: 'Update Channel' }))

    await waitFor(() => assert.equal(fake.writes.length, 1))
    const setting = savedSetting(fake)
    assert.equal(setting.content_host, 'https://cdn.example.com')
    assert.equal(setting.content_connections, 4)
    assert.equal(setting.backend_only_key, 'keep')
  })

  test('clearing both fields removes the keys', async () => {
    const { user, fake } = await openOtherTab(seedance)
    await user.clear(input('content_host'))
    await user.clear(input('content_connections'))
    await user.click(screen.getByRole('button', { name: 'Update Channel' }))

    await waitFor(() => assert.equal(fake.writes.length, 1))
    const setting = savedSetting(fake)
    assert.equal('content_host' in setting, false)
    assert.equal('content_connections' in setting, false)
    assert.equal(setting.backend_only_key, 'keep')
  })

  test('a host with a path or too many connections blocks the save', async () => {
    const { user, fake } = await openOtherTab(seedance)
    await user.type(input('content_host'), '/videos')
    await user.clear(input('content_connections'))
    await user.type(input('content_connections'), '17')
    await user.click(tab('Connection & Models'))
    await user.click(screen.getByRole('button', { name: 'Update Channel' }))

    // getByRole is slow on the full editor DOM; read the active tab directly.
    await waitFor(() =>
      assert.match(
        document.querySelector('[role="tab"][aria-selected="true"]')
          ?.textContent ?? '',
        /^Other Settings/
      )
    )
    await waitFor(() =>
      assert.equal(
        (document.activeElement as HTMLInputElement)?.name,
        'content_host'
      )
    )
    assert.ok(screen.getByText(CONTENT_DOWNLOAD_MESSAGES.INVALID_HOST))
    assert.ok(screen.getByText(CONTENT_DOWNLOAD_MESSAGES.INVALID_CONNECTIONS))
    assert.equal(fake.writes.length, 0)
  })

  test('hidden on channel types without task plugins unless already set', async () => {
    await openOtherTab(channelFixture({ id: 72, type: 14, name: 'claude' }))
    assert.equal(screen.queryByText('Task content download'), null)
    cleanup()
    restore?.()

    await openOtherTab(
      channelFixture({
        id: 73,
        type: 14,
        name: 'claude-with-host',
        setting: JSON.stringify({ content_host: 'https://cdn.example.com' }),
      })
    )
    assert.ok(screen.getByText('Task content download'))
  })
})

const BOUND_HASH = 'a'.repeat(64)
const BUILTIN_HASH = 'b'.repeat(64)

function bindingsRoute(data: unknown, calls: { count: number }) {
  return {
    [`get ${TASK_PLUGIN_PRODUCTION_BINDINGS_PATH}`]: () => {
      calls.count += 1
      return data
    },
  }
}

const BINDINGS = {
  success: true,
  data: [
    {
      channel_id: 71,
      key: 'doubao',
      version: '1.4.0',
      source_hash: BOUND_HASH,
      enabled: true,
      source_stored: true,
      state: 'running',
      builtin_version: '1.5.0',
      builtin_source_hash: BUILTIN_HASH,
      upgrade_available: true,
    },
    {
      channel_id: 99,
      key: 'kling',
      version: '2.0.0',
      source_hash: BUILTIN_HASH,
      enabled: true,
      source_stored: true,
      state: 'running',
      upgrade_available: false,
    },
  ],
}

function signIn(role: number) {
  useAuthStore.getState().auth.setUser({ id: 1, username: 'admin', role })
}

describe('task plugin production binding (read-only)', () => {
  test('Root sees this channel’s binding and how it compares with the embedded build', async () => {
    signIn(100)
    const calls = { count: 0 }
    const { fake } = await openOtherTab(
      seedance,
      bindingsRoute(BINDINGS, calls)
    )

    const heading = await screen.findByText('Task plugin binding')
    const card = heading.closest('section') as HTMLElement
    assert.ok(within(card).getByText('doubao'))
    assert.ok(within(card).getByText('1.4.0'))
    assert.ok(within(card).getByText('Running'))
    assert.ok(within(card).getByText('aaaaaaaaaaaa'))
    assert.ok(within(card).getByText('bbbbbbbbbbbb'))
    assert.ok(within(card).getByText('differs from the bound source'))
    assert.equal(within(card).queryByText('kling'), null)
    // Read-only: nothing to click, nothing written.
    assert.equal(within(card).queryAllByRole('button').length, 0)
    assert.equal(calls.count, 1)
    assert.equal(fake.writes.length, 0)
  })

  test('hidden for admins below Root, without asking for the bindings', async () => {
    signIn(10)
    const calls = { count: 0 }
    await openOtherTab(seedance, bindingsRoute(BINDINGS, calls))
    assert.ok(screen.getByText('Task content download'))
    assert.equal(screen.queryByText('Task plugin binding'), null)
    assert.equal(calls.count, 0)
  })

  test('hidden when the channel has no binding or the list is unavailable', async () => {
    signIn(100)
    const calls = { count: 0 }
    await openOtherTab(
      channelFixture({ id: 74, type: 54, name: 'unbound' }),
      bindingsRoute(BINDINGS, calls)
    )
    await waitFor(() => assert.equal(calls.count, 1))
    assert.equal(screen.queryByText('Task plugin binding'), null)
    cleanup()
    restore?.()

    const failing = { count: 0 }
    await openOtherTab(
      seedance,
      bindingsRoute({ success: false, message: 'denied' }, failing)
    )
    await waitFor(() => assert.equal(failing.count, 1))
    assert.equal(screen.queryByText('Task plugin binding'), null)
  })
})
