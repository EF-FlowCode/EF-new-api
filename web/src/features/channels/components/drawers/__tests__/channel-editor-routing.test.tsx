/*
 * eflow: the channel routing editor on the routing tab (phases 7 / 8):
 * presets, the "other paths" default, per-route mode and Chat fallback,
 * probing, the type defaults of channels without a stored table (the retired
 * keys are ignored and kept), and what reaches the save request for types
 * 1 / 14 / 8 / 62 / 63.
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

function tab(name: string) {
  return screen.getByRole('tab', { name: new RegExp(`^${name}`) })
}

async function openRouting(
  channel: Channel,
  routes?: Parameters<typeof installFakeApi>[0]['routes']
) {
  const user = userEvent.setup()
  const fake = installFakeApi({ channel, routes })
  restore = fake.restore
  renderDrawer({ currentRow: channel })
  await screen.findByDisplayValue(channel.name)
  await user.click(tab('Routing & Mapping'))
  await screen.findByText('Channel routing')
  return { user, fake }
}

async function save(
  user: ReturnType<typeof userEvent.setup>,
  fake: ReturnType<typeof installFakeApi>
) {
  await user.click(screen.getByRole('button', { name: 'Update Channel' }))
  await waitFor(() => assert.equal(fake.writes.length, 1))
  const body = fake.writes[0].body as { settings: string }
  return JSON.parse(body.settings) as Record<string, unknown> & {
    channel_routing?: {
      default?: string
      routes?: Array<Record<string, unknown>>
    }
    advanced_custom?: { advanced_routes: Array<Record<string, unknown>> }
  }
}

function presetButton(label: string): HTMLButtonElement {
  return within(screen.getByRole('group', { name: 'Presets' })).getByRole(
    'button',
    { name: new RegExp(`^${label}`) }
  ) as HTMLButtonElement
}

function routeShape(
  routes: Array<Record<string, unknown>> | undefined
): string[] {
  return (routes ?? []).map(
    (route) =>
      `${route.incoming_path}:${route.mode}:${route.mode === 'proxy' ? route.converter : ''}:${route.fallback_to_chat === true}`
  )
}

function statusText(): string {
  return document.querySelector('[data-routing-status]')?.textContent ?? ''
}

describe('channel routing editor', () => {
  test('OpenAI: without a table the type defaults are shown (retired keys ignored), unchanged saves write no table', async () => {
    const { user, fake } = await openRouting(
      channelFixture({
        id: 91,
        type: 1,
        name: 'oa-defaults',
        settings: JSON.stringify({ upstream_protocols: ['chat', 'responses'] }),
      })
    )
    assert.equal(statusText(), 'Type defaults')
    assert.equal(
      presetButton('Chat and Responses native, Messages to Chat').getAttribute(
        'aria-pressed'
      ),
      'false'
    )
    assert.equal(
      document.querySelectorAll('[data-route-index]').length,
      0,
      'upstream_protocols does not become routes'
    )
    const settings = await save(user, fake)
    assert.equal(settings.channel_routing, undefined)
    assert.deepEqual(settings.upstream_protocols, ['chat', 'responses'])
  })

  test('OpenAI: a preset stores the whole table; Chat fallback can be turned off per route', async () => {
    const { user, fake } = await openRouting(
      channelFixture({
        id: 92,
        type: 1,
        name: 'oa-preset',
        settings: JSON.stringify({ upstream_protocols: ['chat', 'responses'] }),
      })
    )
    await user.click(presetButton('Only Chat native, others to Chat'))
    assert.equal(statusText(), 'Changed; saved with the channel')
    // Route 2 is the Chat entry; its fallback is on by default.
    const fallback = document.getElementById(
      'routing-route-1-fallback'
    ) as HTMLElement
    assert.equal(fallback.getAttribute('aria-checked'), 'true')
    await user.click(fallback)

    const settings = await save(user, fake)
    assert.equal(settings.channel_routing?.default, 'adapter')
    assert.deepEqual(routeShape(settings.channel_routing?.routes), [
      '/v1/messages:proxy:anthropic_messages_to_openai_chat_completions:false',
      '/v1/chat/completions:adapter::false',
      '/v1/responses:proxy:openai_responses_to_openai_chat_completions:false',
    ])
    // The retired keys are left untouched (no dual write).
    assert.deepEqual(settings.upstream_protocols, ['chat', 'responses'])
  })

  test('OpenAI: other paths can be set to not served', async () => {
    const { user, fake } = await openRouting(
      channelFixture({ id: 93, type: 1, name: 'oa-reject' })
    )
    assert.equal(
      screen.getByText('No routes; every path follows “Other paths”.').tagName,
      'P'
    )
    await user.click(screen.getByRole('radio', { name: 'Not served' }))
    const settings = await save(user, fake)
    assert.deepEqual(settings.channel_routing, {
      default: 'reject',
      routes: [],
    })
  })

  test('Anthropic: "Messages only" serves Messages through the adapter', async () => {
    const { user, fake } = await openRouting(
      channelFixture({
        id: 94,
        type: 14,
        name: 'claude-only',
        settings: JSON.stringify({ upstream_protocols: ['messages'] }),
      })
    )
    await user.click(presetButton('Messages only'))
    const settings = await save(user, fake)
    assert.deepEqual(routeShape(settings.channel_routing?.routes), [
      '/v1/messages:adapter::false',
      '/v1/chat/completions:reject::false',
      '/v1/responses:reject::false',
    ])
  })

  test('Anthropic: a route switched to proxy keeps its path; reject hides the fallback', async () => {
    const { user, fake } = await openRouting(
      channelFixture({
        id: 95,
        type: 14,
        name: 'claude-mode',
        settings: JSON.stringify({
          channel_routing: {
            default: 'adapter',
            routes: [
              {
                incoming_path: '/v1/messages',
                mode: 'adapter',
                fallback_to_chat: true,
              },
              {
                incoming_path: '/v1/chat/completions',
                upstream_path: '/v1/chat/completions',
                converter: 'none',
                auth: {
                  type: 'header',
                  name: 'Authorization',
                  value: 'Bearer {api_key}',
                },
                mode: 'proxy',
                fallback_to_chat: true,
              },
              {
                incoming_path: '/v1/responses',
                upstream_path: '/v1/responses',
                converter: 'none',
                auth: {
                  type: 'header',
                  name: 'Authorization',
                  value: 'Bearer {api_key}',
                },
                mode: 'proxy',
                fallback_to_chat: true,
              },
            ],
          },
        }),
      })
    )
    const first = document.querySelector(
      '[data-route-index="0"]'
    ) as HTMLElement
    assert.ok(first.querySelector('#routing-route-0-fallback'))
    await user.click(within(first).getByRole('button', { name: 'Not served' }))
    assert.equal(
      document.querySelector('#routing-route-0-fallback'),
      null,
      'a rejected entry has no fallback'
    )
    const settings = await save(user, fake)
    assert.deepEqual(routeShape(settings.channel_routing?.routes), [
      '/v1/messages:reject::false',
      '/v1/chat/completions:proxy:none:true',
      '/v1/responses:proxy:none:true',
    ])
  })

  test('a stored table round-trips unchanged and shows its confirmation', async () => {
    const table = {
      default: 'adapter',
      routes: [
        { incoming_path: '/v1/messages', mode: 'reject' },
        {
          incoming_path: '/v1/chat/completions',
          mode: 'adapter',
          fallback_to_chat: true,
        },
      ],
      confirmed_at: 1765000000,
      confirmed_by: 1,
    }
    const { user, fake } = await openRouting(
      channelFixture({
        id: 96,
        type: 1,
        name: 'oa-stored',
        settings: JSON.stringify({
          upstream_protocols: ['chat', 'responses'],
          rejected_protocols: ['messages'],
          channel_routing: table,
        }),
      })
    )
    assert.match(statusText(), /^Confirmed /)
    const settings = await save(user, fake)
    assert.deepEqual(settings.channel_routing, table)
  })

  test('Custom: routes and management endpoints edit the stored table only', async () => {
    const retired = {
      advanced_routes: [
        { incoming_path: '/v1/responses', upstream_path: '/old-responses' },
      ],
    }
    const { user, fake } = await openRouting(
      channelFixture({
        id: 97,
        type: 8,
        name: 'custom-routes',
        base_url: 'https://custom.example.com',
        settings: JSON.stringify({
          advanced_custom: retired,
          channel_routing: {
            default: 'reject',
            routes: [
              {
                incoming_path: '/v1/chat/completions',
                upstream_path: '/v1/chat/completions',
                converter: 'none',
                mode: 'proxy',
              },
              {
                incoming_path: '/v1/models',
                upstream_path: '/v1/models',
                converter: 'none',
                mode: 'proxy',
              },
            ],
          },
        }),
      })
    )
    // The management route is edited separately, not as a relay route.
    assert.equal(document.querySelectorAll('[data-route-index]').length, 1)
    assert.equal(
      (document.getElementById('routing-models-path') as HTMLInputElement)
        .value,
      '/v1/models'
    )
    // Advanced Custom channels have no adapter fallback.
    assert.equal(document.querySelector('#routing-route-0-fallback'), null)

    await user.click(presetButton('All three entries native'))
    const settings = await save(user, fake)
    assert.equal(settings.channel_routing?.default, 'reject')
    assert.deepEqual(routeShape(settings.channel_routing?.routes), [
      '/v1/messages:proxy:none:false',
      '/v1/chat/completions:proxy:none:false',
      '/v1/responses:proxy:none:false',
      '/v1/models:proxy:none:false',
    ])
    // The retired advanced_custom is neither rewritten nor removed.
    assert.deepEqual(settings.advanced_custom, retired)
  })

  test('Custom: a retired advanced_custom alone shows the type defaults', async () => {
    const { user, fake } = await openRouting(
      channelFixture({
        id: 89,
        type: 8,
        name: 'custom-retired',
        base_url: 'https://custom.example.com',
        settings: JSON.stringify({
          advanced_custom: {
            advanced_routes: [
              {
                incoming_path: '/v1/chat/completions',
                upstream_path: '/v1/chat/completions',
              },
              { incoming_path: '/v1/models', upstream_path: '/v1/models' },
            ],
          },
        }),
      })
    )
    assert.equal(statusText(), 'Type defaults')
    assert.equal(document.querySelectorAll('[data-route-index]').length, 0)
    assert.equal(
      (document.getElementById('routing-models-path') as HTMLInputElement)
        .value,
      ''
    )
    const settings = await save(user, fake)
    assert.equal(settings.channel_routing, undefined)
    assert.equal(settings.advanced_custom?.advanced_routes.length, 2)
  })

  test('Custom: the connection tab sends route editing to the routing tab', async () => {
    const user = userEvent.setup()
    const channel = channelFixture({ id: 98, type: 8, name: 'custom-link' })
    const fake = installFakeApi({ channel })
    restore = fake.restore
    renderDrawer({ currentRow: channel })
    await screen.findByDisplayValue(channel.name)
    await user.click(screen.getByRole('button', { name: 'Edit routes' }))
    assert.equal(tab('Routing & Mapping').getAttribute('aria-selected'), 'true')
    assert.ok(await screen.findByText('Channel routing'))
  })

  for (const [type, name] of [
    [62, 'vllm'],
    [63, 'sglang'],
  ] as const) {
    test(`type ${type}: the built-in preset is shown and not edited`, async () => {
      const user = userEvent.setup()
      const channel = channelFixture({
        id: 100 + type,
        type,
        name,
        base_url: 'http://local:8000',
      })
      const fake = installFakeApi({ channel })
      restore = fake.restore
      renderDrawer({ currentRow: channel })
      await screen.findByDisplayValue(channel.name)
      await user.click(tab('Routing & Mapping'))
      assert.ok(
        await screen.findByText(
          'Fixed by the built-in route preset of this channel type.'
        )
      )
      assert.equal(screen.queryByText('Channel routing'), null)
      assert.equal(screen.queryByRole('group', { name: 'Presets' }), null)
    })
  }

  test('re-probing recommends a preset and keeps the result for the save', async () => {
    const probe = {
      probed_at: 1765000000,
      model: 'gpt-4o',
      items: [
        { protocol: 'messages', verdict: 'unsupported', traffic_count: 0 },
        { protocol: 'chat', verdict: 'supported', traffic_count: 0 },
        { protocol: 'responses', verdict: 'supported', traffic_count: 0 },
      ],
    }
    let probed = false
    const { user, fake } = await openRouting(
      channelFixture({ id: 99, type: 1, name: 'oa-probe' }),
      {
        'post /api/channel/99/protocols/probe': () => {
          probed = true
          return { success: true, data: probe }
        },
      }
    )
    await user.click(screen.getByRole('button', { name: 'Re-probe' }))
    await waitFor(() => assert.ok(probed))
    await screen.findByText(
      'Recommended preset: Chat and Responses native, Messages to Chat'
    )
    assert.match(
      presetButton('Chat and Responses native, Messages to Chat').textContent ??
        '',
      /Recommended$/
    )
    const settings = await save(user, fake)
    assert.deepEqual(settings.upstream_protocol_probe, probe)
    // Probing alone stores no table.
    assert.equal(settings.channel_routing, undefined)
  })
})
