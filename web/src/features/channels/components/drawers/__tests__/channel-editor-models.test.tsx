/*
 * eflow: inline model discovery in the channel editor (phase 3). Which request
 * runs follows planModelDiscovery: the saved channel for an unchanged edit, a
 * preview with unsaved values once a new key is entered, channel_id for saved
 * Custom (type 8) routes, and a block (shown inline) when the connection
 * changed without a new key. Results are picked inline, go stale when the
 * connection changes, and failures / empty lists are shown in place. Also the
 * configure models dialog and the group multi-select of the models section.
 */
import { useEffect } from 'react'
import type { InternalAxiosRequestConfig } from 'axios'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import {
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import assert from 'node:assert/strict'
import { afterEach, describe, test } from 'node:test'
import type { Channel } from '../../../types'
import { useChannels, ChannelsProvider } from '../../channels-provider'
import { ConfigureModelsDialog } from '../../dialogs/configure-models-dialog'
import { FetchModelsDialog } from '../../dialogs/fetch-models-dialog'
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

type DiscoveryResponse = { success: boolean; data?: string[]; message?: string }

function setupDiscovery(
  channel: Channel | undefined,
  response: DiscoveryResponse = { success: true, data: ['gpt-4o', 'o3'] }
) {
  const calls: Array<{ method: string; url: string; body?: unknown }> = []
  const record = (config: InternalAxiosRequestConfig) => {
    calls.push({
      method: (config.method || 'get').toLowerCase(),
      url: config.url || '',
      body:
        typeof config.data === 'string' ? JSON.parse(config.data) : undefined,
    })
    return response
  }
  const routes: Record<string, (c: InternalAxiosRequestConfig) => unknown> = {
    'post /api/channel/fetch_models': record,
  }
  if (channel) routes[`get /api/channel/fetch_models/${channel.id}`] = record
  const fake = installFakeApi({ channel, routes })
  restore = fake.restore
  return { ...fake, calls }
}

async function openEdit(channel: Channel, response?: DiscoveryResponse) {
  const fake = setupDiscovery(channel, response)
  renderDrawer({ currentRow: channel })
  await screen.findByDisplayValue(channel.name)
  return fake
}

function fetchButton() {
  return screen.getByRole('button', { name: 'Fetch from Upstream' })
}

function discoveryRegion() {
  return screen.getByRole('region', { name: 'Fetch from Upstream' })
}

function field(name: string) {
  return document.querySelector(`[name="${name}"]`) as
    | HTMLInputElement
    | HTMLTextAreaElement
}

describe('inline model discovery', () => {
  test('an unchanged edit lists the saved channel and picks models inline', async () => {
    const user = userEvent.setup()
    const fake = await openEdit(
      channelFixture({ id: 51, name: 'saved', models: 'gpt-4o' })
    )

    await user.click(fetchButton())
    await within(discoveryRegion()).findByText(
      'Model discovery uses the saved channel connection settings.'
    )
    assert.deepEqual(fake.calls, [
      { method: 'get', url: '/api/channel/fetch_models/51', body: undefined },
    ])
    assert.ok(screen.getByRole('tab', { name: 'New Models (1)' }))

    await user.click(screen.getByRole('checkbox', { name: 'o3' }))
    await user.click(screen.getByRole('button', { name: 'Update Channel' }))
    await waitFor(() => assert.equal(fake.writes.length, 1))
    assert.equal(
      (fake.writes[0].body as { models: string }).models,
      'gpt-4o,o3'
    )
  })

  test('the editor no longer opens the fetch models dialog', async () => {
    const user = userEvent.setup()
    await openEdit(channelFixture({ id: 52, name: 'nodialog' }))
    await user.click(fetchButton())
    await within(discoveryRegion()).findByRole('checkbox', { name: 'o3' })
    assert.equal(screen.queryByRole('dialog', { name: 'Fetch Models' }), null)
  })

  test('a changed Base URL without a new key is blocked inline, a new key previews it', async () => {
    const user = userEvent.setup()
    const fake = await openEdit(
      channelFixture({
        id: 53,
        name: 'moved',
        base_url: 'https://old.example.com',
      })
    )
    await user.clear(field('base_url'))
    await user.type(field('base_url'), 'https://new.example.com')
    await user.click(fetchButton())
    await within(discoveryRegion()).findByText(
      'Enter a new API key to fetch models with unsaved connection settings'
    )
    assert.equal(fake.calls.length, 0)

    await user.type(field('key'), 'sk-new')
    assert.equal(
      screen.queryByText(
        'Enter a new API key to fetch models with unsaved connection settings'
      ),
      null
    )
    await user.click(fetchButton())
    await within(discoveryRegion()).findByRole('checkbox', { name: 'o3' })
    assert.equal(fake.calls.length, 1)
    assert.equal(fake.calls[0].method, 'post')
    const body = fake.calls[0].body as Record<string, unknown>
    assert.equal(body.key, 'sk-new')
    assert.equal(body.base_url, 'https://new.example.com')
    assert.equal(body.channel_id, undefined)
    assert.equal(
      screen.queryByText(
        'Model discovery uses the saved channel connection settings.'
      ),
      null
    )
  })

  test('changing the connection after a fetch marks the result stale', async () => {
    const user = userEvent.setup()
    const fake = await openEdit(channelFixture({ id: 54, name: 'stale' }))
    await user.click(fetchButton())
    await within(discoveryRegion()).findByRole('checkbox', { name: 'o3' })

    await user.type(field('key'), 'sk-other')
    await within(discoveryRegion()).findByText(
      'Connection settings changed. Fetch models again to refresh the list.'
    )
    assert.equal(screen.queryByRole('checkbox', { name: 'o3' }), null)

    await user.click(
      within(discoveryRegion()).getByRole('button', { name: 'Fetch Models' })
    )
    await within(discoveryRegion()).findByRole('checkbox', { name: 'o3' })
    assert.equal(fake.calls.length, 2)
    assert.equal(fake.calls[1].method, 'post')
  })

  test('an upstream failure is shown in place with a retry', async () => {
    const user = userEvent.setup()
    const fake = await openEdit(channelFixture({ id: 55, name: 'fails' }), {
      success: false,
      message: 'upstream said 401',
    })
    await user.click(fetchButton())
    await within(discoveryRegion()).findByText('Failed to fetch models')
    assert.ok(within(discoveryRegion()).getByText('upstream said 401'))
    await user.click(
      within(discoveryRegion()).getByRole('button', { name: 'Retry' })
    )
    await waitFor(() => assert.equal(fake.calls.length, 2))
  })

  test('an empty upstream list says so and the panel can be closed', async () => {
    const user = userEvent.setup()
    await openEdit(channelFixture({ id: 56, name: 'empty' }), {
      success: true,
      data: [],
    })
    await user.click(fetchButton())
    await within(discoveryRegion()).findByText(
      'No models returned by the upstream'
    )
    await user.click(
      within(discoveryRegion()).getByRole('button', { name: 'Close' })
    )
    assert.equal(
      screen.queryByRole('region', { name: 'Fetch from Upstream' }),
      null
    )
  })

  test('new and removed models are split against the models the channel had', async () => {
    const user = userEvent.setup()
    await openEdit(
      channelFixture({ id: 57, name: 'diff', models: 'gpt-4o,old-model' }),
      { success: true, data: ['gpt-4o', 'new-model'] }
    )
    await user.click(fetchButton())
    await within(discoveryRegion()).findByRole('tab', {
      name: 'New Models (1)',
    })
    assert.ok(screen.getByRole('tab', { name: 'Existing Models (1)' }))
    await user.click(screen.getByRole('tab', { name: 'Removed Models (1)' }))
    const removed = screen.getByRole('checkbox', { name: 'old-model' })
    assert.equal(removed.getAttribute('aria-checked'), 'true')
    await user.click(removed)
    assert.equal(removed.getAttribute('aria-checked'), 'false')
  })

  test('a saved Custom channel previews its model-list route with channel_id', async () => {
    const user = userEvent.setup()
    const routing = {
      default: 'adapter',
      routes: [
        {
          incoming_path: '/v1/models',
          upstream_path: '/models',
          mode: 'proxy',
        },
      ],
    }
    const fake = await openEdit(
      channelFixture({
        id: 58,
        type: 8,
        name: 'custom',
        base_url: 'https://custom.example.com',
        settings: JSON.stringify({ channel_routing: routing }),
      })
    )
    await user.click(fetchButton())
    await within(discoveryRegion()).findByRole('checkbox', { name: 'o3' })
    assert.equal(fake.calls[0].method, 'post')
    const body = fake.calls[0].body as Record<string, unknown>
    assert.equal(body.channel_id, 58)
    assert.equal(body.key, undefined)
    assert.deepEqual(JSON.parse(body.channel_routing as string), routing)
    assert.equal(body.advanced_custom, undefined)
  })

  for (const [label, type] of [
    ['Codex', 57],
    ['VolcEngine', 45],
    ['DoubaoVideo', 54],
  ] as const) {
    test(`${label} channels can fetch models`, async () => {
      const user = userEvent.setup()
      const fake = await openEdit(
        channelFixture({ id: 60 + type, type, name: label })
      )
      await user.click(fetchButton())
      await within(discoveryRegion()).findByRole('checkbox', { name: 'o3' })
      assert.equal(fake.calls[0].url, `/api/channel/fetch_models/${60 + type}`)
    })
  }

  test('a new channel needs a key first, then previews the typed values', async () => {
    const user = userEvent.setup()
    const fake = setupDiscovery(undefined)
    renderDrawer({})
    // New channels pick a provider first.
    await user.click(await screen.findByRole('option', { name: 'OpenAI #1' }))
    await screen.findByText('Add Mode')
    await user.click(fetchButton())
    await within(discoveryRegion()).findByText('Please enter API key first')
    assert.equal(fake.calls.length, 0)

    await user.type(field('key'), 'sk-create')
    await user.click(fetchButton())
    await within(discoveryRegion()).findByRole('checkbox', { name: 'o3' })
    assert.equal(fake.calls[0].method, 'post')
    assert.equal((fake.calls[0].body as { key: string }).key, 'sk-create')
    // No change split when creating: one grouped list.
    assert.equal(screen.queryByRole('tab', { name: /New Models/ }), null)
  })
})

describe('models section multi-selects', () => {
  function modelsInput() {
    return screen.getByRole('combobox', {
      name: 'Select models or add custom ones',
    })
  }

  test('custom models are added in the model multi-select: a pasted list or Enter', async () => {
    const user = userEvent.setup()
    const fake = await openEdit(
      channelFixture({ id: 73, name: 'custom-models', models: 'gpt-4o' })
    )
    assert.equal(
      screen.queryByPlaceholderText('Add custom model(s), comma-separated'),
      null
    )
    await user.click(modelsInput())
    await user.paste('custom-a, custom-b\ngpt-4o')
    await user.type(modelsInput(), 'custom-c')
    assert.ok(
      screen.getByRole('option', { name: 'Add custom model "custom-c"' })
    )
    await user.keyboard('{Enter}')

    await user.click(screen.getByRole('button', { name: 'Update Channel' }))
    await waitFor(() => assert.equal(fake.writes.length, 1))
    assert.equal(
      (fake.writes[0].body as { models: string }).models,
      'gpt-4o,custom-a,custom-b,custom-c'
    )
  })

  test('a long model list shows the first chips and "+N more"', async () => {
    const models = Array.from({ length: 10 }, (_, i) => `m-${i}`).join(',')
    await openEdit(channelFixture({ id: 74, name: 'many', models }))
    assert.ok(screen.getByRole('button', { name: 'm-7' }))
    assert.equal(screen.queryByRole('button', { name: 'm-8' }), null)
    assert.ok(screen.getByRole('button', { name: '+2 more' }))
  })
  test('groups are still picked from the group multi-select and saved', async () => {
    const user = userEvent.setup()
    const fake = await openEdit(channelFixture({ id: 70, name: 'groups' }))
    const groupInput = screen.getByRole('combobox', {
      name: 'Please Select user groups that can access this channel.',
    })
    await user.click(groupInput)
    await user.click(screen.getByRole('option', { name: 'vip' }))
    await user.click(screen.getByRole('button', { name: 'Update Channel' }))
    await waitFor(() => assert.equal(fake.writes.length, 1))
    assert.equal(
      (fake.writes[0].body as { group: string }).group,
      'default,vip'
    )
  })
})

describe('configure models dialog', () => {
  test('keeps only the models left checked in the drawer', async () => {
    const user = userEvent.setup()
    const fake = await openEdit(
      channelFixture({ id: 71, name: 'configure', models: 'gpt-4o,o3' })
    )
    await user.click(screen.getByRole('button', { name: 'Configure Models' }))
    const dialog = await screen.findByRole('dialog', {
      name: 'Configure Models',
    })
    assert.ok(within(dialog).getByText('Current models: 2'))
    await user.click(within(dialog).getByRole('checkbox', { name: 'o3' }))
    await user.click(within(dialog).getByRole('button', { name: 'Apply' }))
    await waitFor(() =>
      assert.equal(
        screen.queryByRole('dialog', { name: 'Configure Models' }),
        null
      )
    )

    await user.click(screen.getByRole('button', { name: 'Update Channel' }))
    await waitFor(() => assert.equal(fake.writes.length, 1))
    assert.equal((fake.writes[0].body as { models: string }).models, 'gpt-4o')
  })

  test('cancel leaves the models unchanged', async () => {
    const user = userEvent.setup()
    const fake = await openEdit(
      channelFixture({ id: 72, name: 'cancel', models: 'gpt-4o,o3' })
    )
    await user.click(screen.getByRole('button', { name: 'Configure Models' }))
    const dialog = await screen.findByRole('dialog', {
      name: 'Configure Models',
    })
    await user.click(within(dialog).getByRole('checkbox', { name: 'o3' }))
    await user.click(within(dialog).getByRole('button', { name: 'Cancel' }))
    await user.click(screen.getByRole('button', { name: 'Update Channel' }))
    await waitFor(() => assert.equal(fake.writes.length, 1))
    assert.equal(
      (fake.writes[0].body as { models: string }).models,
      'gpt-4o,o3'
    )
  })

  test('a redirect applies the picks, keeps the model and hands it over', async () => {
    const user = userEvent.setup()
    const applied: string[][] = []
    const redirected: string[] = []
    let open = true
    render(
      <QueryClientProvider client={new QueryClient()}>
        <ConfigureModelsDialog
          open
          models={['gpt-4o', 'o3']}
          onOpenChange={(next) => {
            open = next
          }}
          onApply={(models) => applied.push(models)}
          onRedirect={(model) => redirected.push(model)}
        />
      </QueryClientProvider>
    )
    await user.click(screen.getByRole('checkbox', { name: 'o3' }))
    await user.click(screen.getByRole('button', { name: 'Redirect o3' }))
    assert.deepEqual(applied, [['gpt-4o', 'o3']])
    assert.deepEqual(redirected, ['o3'])
    assert.equal(open, false)
  })
})

describe('channel list fetch models action', () => {
  function SelectRow(props: { channel: Channel }) {
    const { setCurrentRow } = useChannels()
    useEffect(
      () => setCurrentRow(props.channel),
      [props.channel, setCurrentRow]
    )
    return null
  }

  test('still lists the saved channel and saves the picked models to it', async () => {
    const user = userEvent.setup()
    const channel = channelFixture({ id: 75, name: 'row', models: 'gpt-4o' })
    const fake = setupDiscovery(channel)
    render(
      <QueryClientProvider client={new QueryClient()}>
        <ChannelsProvider>
          <SelectRow channel={channel} />
          <FetchModelsDialog open onOpenChange={() => undefined} />
        </ChannelsProvider>
      </QueryClientProvider>
    )
    const dialog = await screen.findByRole('dialog', { name: 'Fetch Models' })
    await within(dialog).findByRole('tab', { name: 'New Models (1)' })
    assert.deepEqual(fake.calls[0], {
      method: 'get',
      url: '/api/channel/fetch_models/75',
      body: undefined,
    })
    await user.click(within(dialog).getByRole('checkbox', { name: 'o3' }))
    await user.click(
      within(dialog).getByRole('button', { name: 'Save Models' })
    )
    await waitFor(() => assert.equal(fake.writes.length, 1))
    assert.deepEqual(fake.writes[0].body, { id: 75, models: 'gpt-4o,o3' })
  })
})
