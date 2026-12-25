/*
 * eflow: the model redirect workbench inside the channel drawer — mapping
 * editor candidates and guardrails, Escape handling, and (later sections) the
 * batch dialog, the model-list sync and the floating redirect panel.
 */
import { cleanup, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import assert from 'node:assert/strict'
import { afterEach, describe, test } from 'node:test'
import type { Channel } from '../../../types'
import { assertFocused, spy } from '../../__tests__/dom-test-utils'
import { ChannelMutateDrawer } from '../channel-mutate-drawer'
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

async function openEdit(
  channel: Channel,
  onOpenChange?: (open: boolean) => void
) {
  const fake = installFakeApi({ channel })
  restore = fake.restore
  renderDrawer({ currentRow: channel, onOpenChange })
  await screen.findByDisplayValue(channel.name)
  return fake
}

type UpdateBody = { models: string; model_mapping: string }

describe('channel editor: mapping editor', () => {
  test('mapping fields offer the channel models and all known models as candidates', async () => {
    const user = userEvent.setup()
    await openEdit(
      channelFixture({ id: 61, name: 'cands', models: 'chan-a,chan-b' })
    )
    await user.click(tab('Routing & Mapping'))
    await user.click(screen.getByRole('button', { name: 'Add Mapping' }))
    const source = screen.getByRole('combobox', { name: 'Request Model Name' })
    await waitFor(() => assertFocused(source))
    assert.deepEqual(
      screen.getAllByRole('option').map((option) => option.textContent),
      ['chan-a', 'chan-b']
    )
    await user.click(screen.getByRole('option', { name: 'chan-a' }))
    await user.click(
      screen.getByRole('combobox', { name: 'Upstream Model Name' })
    )
    const targets = screen
      .getAllByRole('option')
      .map((option) => option.textContent)
    assert.ok(targets.includes('gpt-4o-mini'))
    assert.ok(targets.includes('chan-b'))
  })

  test('the missing-model hint adds the mapped names to the model list', async () => {
    const user = userEvent.setup()
    const fake = await openEdit(
      channelFixture({
        id: 62,
        name: 'missing',
        models: 'gpt-4o',
        model_mapping: '{"alias-model":"gpt-4o"}',
      })
    )
    await user.click(tab('Routing & Mapping'))
    await user.click(screen.getByRole('button', { name: 'Add missing models' }))
    assert.equal(
      screen.queryByRole('button', { name: 'Add missing models' }),
      null
    )
    await user.click(screen.getByRole('button', { name: 'Update Channel' }))
    await waitFor(() => assert.equal(fake.writes.length, 1))
    assert.equal(
      (fake.writes[0].body as UpdateBody).models,
      'gpt-4o,alias-model'
    )
  })

  test('Escape closes an open suggestion list before it closes the drawer', async () => {
    const user = userEvent.setup()
    const onOpenChange = spy<[boolean]>()
    await openEdit(
      channelFixture({
        id: 63,
        name: 'escape',
        models: 'gpt-4o',
        model_mapping: '{"gpt-4o":"up"}',
      }),
      onOpenChange
    )
    await user.click(tab('Routing & Mapping'))
    const source = screen.getByRole('combobox', { name: 'Request Model Name' })
    await user.click(source)
    assert.equal(source.getAttribute('aria-expanded'), 'true')
    await user.keyboard('{Escape}')
    assert.equal(source.getAttribute('aria-expanded'), 'false')
    assert.deepEqual(onOpenChange.calls, [])
    await user.keyboard('{Escape}')
    assert.deepEqual(onOpenChange.calls, [[false]])
  })
})

async function batchAliasSuffix(
  user: ReturnType<typeof userEvent.setup>,
  model: string,
  suffix: string,
  options: { sync?: boolean } = {}
) {
  await user.click(screen.getByRole('button', { name: 'Batch Add' }))
  const dialog = within(
    await screen.findByRole('dialog', { name: 'Batch add mappings' })
  )
  await user.click(
    dialog.getByRole('radio', { name: 'Create aliases for users' })
  )
  await user.click(dialog.getByRole('checkbox', { name: model }))
  await user.type(dialog.getByRole('textbox', { name: 'Suffix' }), suffix)
  if (options.sync) {
    await user.click(
      dialog.getByRole('checkbox', { name: /Publish the request names/ })
    )
  }
  await user.click(dialog.getByRole('button', { name: 'Add 1 mapping(s)' }))
  await waitFor(() =>
    assert.equal(
      screen.queryByRole('dialog', { name: 'Batch add mappings' }),
      null
    )
  )
}

describe('channel editor: batch mapping', () => {
  test('without the sync the batch only adds mappings and saving still asks about missing models', async () => {
    const user = userEvent.setup()
    const fake = await openEdit(
      channelFixture({ id: 71, name: 'batch', models: 'gpt-4o-all' })
    )
    await user.click(tab('Routing & Mapping'))
    await batchAliasSuffix(user, 'gpt-4o-all', '-all')
    assert.ok(screen.getByDisplayValue('gpt-4o'))

    await user.click(screen.getByRole('button', { name: 'Update Channel' }))
    // The model list was left alone, so the save-time safety net fires.
    const confirm = await screen.findByRole('alertdialog')
    assert.match(confirm.textContent ?? '', /gpt-4o/)
    assert.equal(fake.writes.length, 0)
  })

  test('a synced batch does not revert mapping rows deleted without syncing (upstream be5e3153d)', async () => {
    const user = userEvent.setup()
    const fake = await openEdit(
      channelFixture({
        id: 72,
        name: 'rebase',
        models: 'custom-model,upstream-model',
        model_mapping: '{"custom-model":"custom-upstream"}',
      })
    )
    await user.click(tab('Routing & Mapping'))
    await user.click(screen.getByRole('button', { name: 'Delete mapping' }))
    await batchAliasSuffix(user, 'upstream-model', '-model', { sync: true })

    await user.click(screen.getByRole('button', { name: 'Update Channel' }))
    await waitFor(() => assert.equal(fake.writes.length, 1))
    const body = fake.writes[0].body as UpdateBody
    assert.equal(body.models, 'custom-model,upstream')
    assert.deepEqual(JSON.parse(body.model_mapping), {
      upstream: 'upstream-model',
    })
  })
})

const NARROW_WIDTH = window.innerWidth

function setViewportWidth(width: number) {
  Object.defineProperty(window, 'innerWidth', {
    configurable: true,
    writable: true,
    value: width,
  })
}

function redirectPanel() {
  return screen.getByRole('complementary', { name: /Model redirects/ })
}

/** Adds `from → to` in the floating panel and settles the edit with Enter. */
async function addPanelMapping(
  user: ReturnType<typeof userEvent.setup>,
  from: string,
  to: string
) {
  const panel = within(redirectPanel())
  await user.click(panel.getByRole('button', { name: 'Add Mapping' }))
  const sources = panel.getAllByRole('combobox', { name: 'Request Model Name' })
  const targets = panel.getAllByRole('combobox', {
    name: 'Upstream Model Name',
  })
  await user.type(sources[sources.length - 1], from)
  await user.type(targets[targets.length - 1], `${to}{Enter}`)
}

describe('channel editor: floating redirect panel', () => {
  afterEach(() => {
    setViewportWidth(NARROW_WIDTH)
    window.localStorage.clear()
  })

  test('narrow viewports keep editing on the routing tab without a panel', async () => {
    const user = userEvent.setup()
    setViewportWidth(1200)
    await openEdit(channelFixture({ id: 81, name: 'narrow' }))
    await user.click(tab('Routing & Mapping'))
    assert.equal(screen.queryByRole('button', { name: 'Redirect panel' }), null)
    assert.ok(screen.getByRole('button', { name: 'Add Mapping' }))
  })

  test('the panel floats inside the drawer: using it neither closes the drawer nor loses focus, and its edits are saved', async () => {
    const user = userEvent.setup()
    setViewportWidth(1440)
    const onOpenChange = spy<[boolean]>()
    const fake = await openEdit(
      channelFixture({ id: 82, name: 'panel', models: 'gpt-4o-all' }),
      onOpenChange
    )
    await user.click(tab('Routing & Mapping'))
    await user.click(screen.getByRole('button', { name: 'Redirect panel' }))

    const panel = redirectPanel()
    assert.ok(screen.getByRole('dialog').contains(panel))
    assert.equal(panel.style.position, 'fixed')
    assert.ok(
      screen.getByText('Model mappings are being edited in the floating panel.')
    )
    assert.equal(
      screen.getAllByRole('button', { name: 'Add Mapping' }).length,
      1
    )

    // Dragging by the header and working in the panel stay inside the modal.
    const handle = within(panel).getByTitle('Drag to move')
    await user.pointer([
      { keys: '[MouseLeft>]', target: handle, coords: { x: 50, y: 30 } },
      { target: handle, coords: { x: 90, y: 60 } },
      { keys: '[/MouseLeft]', target: handle },
    ])
    await addPanelMapping(user, 'gpt-4o', 'gpt-4o-all')
    assertFocused(
      within(panel).getAllByRole('combobox', { name: 'Upstream Model Name' })[0]
    )
    assert.deepEqual(onOpenChange.calls, [])
    assert.ok(screen.getByRole('dialog'))
    // The model-list sync is off by default.
    const sync = within(panel).getByRole('checkbox', {
      name: /Publish the request names/,
    })
    assert.equal(sync.getAttribute('aria-checked'), 'false')

    // The routing tab gets the editor back once the panel closes.
    await user.click(
      screen.getByRole('button', { name: 'Close the panel to edit here' })
    )
    assert.equal(
      screen.queryByRole('complementary', { name: /Model redirects/ }),
      null
    )
    assert.ok(screen.getByDisplayValue('gpt-4o'))

    await user.click(screen.getByRole('button', { name: 'Update Channel' }))
    // Sync off: the model list is unchanged, so the save asks about the
    // request name that is not in it yet.
    const confirm = await screen.findByRole('alertdialog')
    assert.match(confirm.textContent ?? '', /gpt-4o/)
    assert.equal(fake.writes.length, 0)
  })

  test('with the sync on, a settled panel edit publishes the request name and hides the upstream name', async () => {
    const user = userEvent.setup()
    setViewportWidth(1440)
    const fake = await openEdit(
      channelFixture({ id: 83, name: 'synced', models: 'o3,gpt-4o-all' })
    )
    await user.click(tab('Routing & Mapping'))
    await user.click(screen.getByRole('button', { name: 'Redirect panel' }))
    await user.click(
      within(redirectPanel()).getByRole('checkbox', {
        name: /Publish the request names/,
      })
    )
    await addPanelMapping(user, 'gpt-4o', 'gpt-4o-all')

    await user.click(screen.getByRole('button', { name: 'Update Channel' }))
    await waitFor(() => assert.equal(fake.writes.length, 1))
    const body = fake.writes[0].body as UpdateBody
    assert.equal(body.models, 'o3,gpt-4o')
    assert.deepEqual(JSON.parse(body.model_mapping), { 'gpt-4o': 'gpt-4o-all' })
  })

  test('switching channels closes the panel and does not restore models hidden in the previous channel (upstream be5e3153d)', async () => {
    const user = userEvent.setup()
    setViewportWidth(1440)
    const first = channelFixture({
      id: 84,
      name: 'first',
      models: 'custom-model,upstream-model',
    })
    const second = channelFixture({
      id: 85,
      name: 'second',
      models: 'second-model,other-model',
    })
    const fake = installFakeApi({
      channel: first,
      routes: {
        'get /api/channel/85': () => ({ success: true, data: second }),
      },
    })
    restore = fake.restore
    const view = renderDrawer({ currentRow: first })
    await screen.findByDisplayValue('first')
    await user.click(tab('Routing & Mapping'))
    await user.click(screen.getByRole('button', { name: 'Redirect panel' }))
    await user.click(
      within(redirectPanel()).getByRole('checkbox', {
        name: /Publish the request names/,
      })
    )
    await addPanelMapping(user, 'upstream', 'upstream-model')

    view.rerender(
      <ChannelMutateDrawer
        open
        onOpenChange={() => undefined}
        currentRow={second}
      />
    )
    await screen.findByDisplayValue('second')
    assert.equal(
      screen.queryByRole('complementary', { name: /Model redirects/ }),
      null
    )
    await user.click(tab('Routing & Mapping'))
    await user.click(screen.getByRole('button', { name: 'Redirect panel' }))
    // The sync stays switched on for the session.
    assert.equal(
      within(redirectPanel())
        .getByRole('checkbox', { name: /Publish the request names/ })
        .getAttribute('aria-checked'),
      'true'
    )
    await addPanelMapping(user, 'other', 'other-model')

    await user.click(screen.getByRole('button', { name: 'Update Channel' }))
    await waitFor(() => assert.equal(fake.writes.length, 1))
    assert.equal(fake.writes[0].url, '/api/channel/')
    const body = fake.writes[0].body as UpdateBody & { id: number }
    assert.equal(body.id, 85)
    assert.equal(body.models, 'second-model,other')
  })
})

// Phases 3 ↔ 4: model discovery, the models picker and the configure dialog
// hand redirects to the workbench.
async function openWithDiscovery(channel: Channel, upstream: string[]) {
  const fake = installFakeApi({
    channel,
    routes: {
      [`get /api/channel/fetch_models/${channel.id}`]: () => ({
        success: true,
        data: upstream,
      }),
    },
  })
  restore = fake.restore
  renderDrawer({ currentRow: channel })
  await screen.findByDisplayValue(channel.name)
  return fake
}

function discoveryRegion() {
  return screen.getByRole('region', { name: 'Fetch from Upstream' })
}

async function fetchUpstream(user: ReturnType<typeof userEvent.setup>) {
  await user.click(screen.getByRole('button', { name: 'Fetch from Upstream' }))
  await within(discoveryRegion()).findByRole('button', {
    name: 'Batch redirect',
  })
}

describe('channel editor: redirects from the models area', () => {
  afterEach(() => {
    setViewportWidth(NARROW_WIDTH)
    window.localStorage.clear()
  })

  test('redirected request names carry a hint, fetched targets show their alias, and the count links to the mapping', async () => {
    const user = userEvent.setup()
    await openWithDiscovery(
      channelFixture({
        id: 91,
        name: 'hints',
        models: 'alias-model,o3',
        model_mapping: '{"alias-model":"real-model"}',
      }),
      ['real-model', 'o3']
    )
    assert.ok(document.querySelector('[title="Redirects to real-model"]'))
    assert.ok(screen.getByText('1 model(s) redirected'))

    await fetchUpstream(user)
    assert.ok(
      within(discoveryRegion()).getByLabelText('Published as alias-model')
    )

    await user.click(screen.getByRole('button', { name: 'Edit mapping' }))
    assert.equal(tab('Routing & Mapping').getAttribute('aria-selected'), 'true')
  })

  test('redirecting a fetched model opens the panel with the upstream name as target and offers the upstream list', async () => {
    const user = userEvent.setup()
    setViewportWidth(1440)
    await openWithDiscovery(
      channelFixture({ id: 92, name: 'fetched', models: 'gpt-4o' }),
      ['gpt-4o', 'vendor/new-model']
    )
    await fetchUpstream(user)
    assert.ok(
      within(discoveryRegion()).getByRole('button', { name: 'Redirect panel' })
    )
    await user.click(
      within(discoveryRegion()).getByRole('button', {
        name: 'Redirect vendor/new-model',
      })
    )
    const panel = within(redirectPanel())
    assert.ok(panel.getByDisplayValue('vendor/new-model'))
    assert.ok(
      within(discoveryRegion()).getByRole('button', {
        name: 'Hide redirect panel',
      })
    )

    // The fetched upstream names are candidates in the panel's target column.
    const targets = panel.getAllByRole('combobox', {
      name: 'Upstream Model Name',
    })
    await user.click(panel.getByRole('button', { name: 'Add Mapping' }))
    const fresh = panel.getAllByRole('combobox', {
      name: 'Upstream Model Name',
    })
    assert.equal(fresh.length, targets.length + 1)
    await user.click(fresh[fresh.length - 1])
    assert.ok(
      screen
        .getAllByRole('option')
        .some((option) => option.textContent === 'vendor/new-model')
    )
  })

  test('batch redirect from the discovery area starts from the upstream list', async () => {
    const user = userEvent.setup()
    await openWithDiscovery(
      channelFixture({ id: 93, name: 'batch-up', models: 'gpt-4o' }),
      ['gpt-4o', 'o3', 'o4-mini']
    )
    await fetchUpstream(user)
    await user.click(
      within(discoveryRegion()).getByRole('button', { name: 'Batch redirect' })
    )
    const dialog = within(
      await screen.findByRole('dialog', { name: 'Batch add mappings' })
    )
    const upstreamTab = dialog.getByRole('tab', {
      name: 'Upstream model list (3)',
    })
    assert.equal(upstreamTab.getAttribute('aria-selected'), 'true')
    assert.ok(dialog.getByRole('checkbox', { name: 'o4-mini' }))
  })

  test('redirecting from the configure dialog opens a mapping row for the channel model', async () => {
    const user = userEvent.setup()
    await openEdit(
      channelFixture({ id: 94, name: 'configure', models: 'gpt-4o,o3' })
    )
    await user.click(screen.getByRole('button', { name: 'Configure Models' }))
    const dialog = within(
      await screen.findByRole('dialog', { name: 'Configure Models' })
    )
    await user.click(dialog.getByRole('button', { name: 'Redirect o3' }))
    await waitFor(() =>
      assert.equal(
        tab('Routing & Mapping').getAttribute('aria-selected'),
        'true'
      )
    )
    const sources = screen.getAllByRole('combobox', {
      name: 'Request Model Name',
    }) as HTMLInputElement[]
    assert.ok(sources.some((input) => input.value === 'o3'))
  })
})
