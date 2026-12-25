/*
 * eflow: golden payloads for the channel editor. Opening a channel and saving
 * without edits must send exactly what the data layer produces on its own
 * (see expectedUnchangedUpdate). Guards the editor restructuring: a field that
 * is no longer rendered, or a control that rewrites its value on mount, breaks
 * the equality.
 */
import { cleanup, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import assert from 'node:assert/strict'
import { afterEach, describe, test } from 'node:test'
import type { Channel } from '../../../types'
import {
  channelFixture,
  expectedUnchangedUpdate,
  installFakeApi,
  renderDrawer,
} from './channel-drawer-harness'

let restore: (() => void) | undefined

afterEach(() => {
  cleanup()
  restore?.()
  restore = undefined
})

const FIXTURES: Array<[string, Channel]> = [
  [
    'OpenAI with every editor section filled',
    channelFixture({
      id: 11,
      type: 1,
      name: 'openai-full',
      openai_organization: 'org-x',
      base_url: 'https://up.example.com',
      models: 'gpt-4o,gpt-4o-mini',
      group: 'default,vip',
      model_mapping: '{"gpt-4o":"gpt-4o-2024-08-06"}',
      status_code_mapping: '{"429":"503"}',
      priority: 5,
      weight: 3,
      test_model: 'gpt-4o-mini',
      auto_ban: 0,
      tag: 'tg',
      remark: 'rm',
      param_override: '{"temperature":0.5}',
      header_override: '{"X-A":"b"}',
      setting: JSON.stringify({
        force_format: true,
        thinking_to_content: true,
        proxy: 'socks5://proxy:1080',
        system_prompt: 'sp',
        system_prompt_override: true,
        http_protocol: 'http1',
        content_host: 'https://cdn.example.com',
        content_connections: 4,
      }),
      settings: JSON.stringify({
        upstream_protocols: ['chat', 'responses'],
        upstream_protocols_confirmed_at: 123,
        allow_service_tier: true,
        disable_store: true,
        allow_safety_identifier: true,
        upstream_model_update_check_enabled: true,
        upstream_model_update_ignored_models: ['old-model'],
        ratio_sync_access_token: 'tok',
        ratio_sync_user_id: 7,
        backend_only_key: 'keep',
        supported_endpoint_types: ['openai'],
      }),
    }),
  ],
  [
    'Azure',
    channelFixture({
      id: 12,
      type: 3,
      name: 'azure',
      base_url: 'https://res.openai.azure.com',
      other: '2025-04-01-preview',
      settings: JSON.stringify({ azure_responses_version: 'preview' }),
    }),
  ],
  [
    'Custom with a retired advanced_custom and no table',
    channelFixture({
      id: 13,
      type: 8,
      name: 'custom',
      base_url: 'https://custom.example.com/{model}',
      settings: JSON.stringify({
        advanced_custom: {
          advanced_routes: [
            {
              incoming_path: '/v1/chat/completions',
              upstream_path: '/v1/chat/completions',
            },
          ],
        },
      }),
    }),
  ],
  [
    'Anthropic with Claude passthrough flags',
    channelFixture({
      id: 14,
      type: 14,
      name: 'claude',
      models: 'claude-opus-4-7',
      settings: JSON.stringify({
        allow_inference_geo: true,
        allow_speed: true,
        claude_beta_query: true,
        upstream_protocols: ['messages'],
      }),
    }),
  ],
  [
    'AWS Mantle with API key',
    channelFixture({
      id: 15,
      type: 33,
      name: 'aws',
      models: 'claude-opus-4-7',
      settings: JSON.stringify({
        aws_key_type: 'api_key',
        aws_api_type: 'mantle',
      }),
    }),
  ],
  [
    'Vertex API key with project and v1beta1',
    channelFixture({
      id: 16,
      type: 41,
      name: 'vertex',
      other: '{"default":"us-central1"}',
      settings: JSON.stringify({
        vertex_key_type: 'api_key',
        vertex_project_id: 'p1',
        vertex_api_version: 'v1beta1',
      }),
    }),
  ],
  [
    'VolcEngine on a non-default region',
    channelFixture({
      id: 17,
      type: 45,
      name: 'volc',
      base_url: 'https://ark.ap-southeast.bytepluses.com',
    }),
  ],
  [
    'Codex',
    channelFixture({ id: 18, type: 57, name: 'codex', models: 'gpt-5' }),
  ],
  [
    'vLLM preset',
    channelFixture({
      id: 19,
      type: 62,
      name: 'vllm',
      base_url: 'http://vllm:8000',
    }),
  ],
  [
    'Ali private media type',
    channelFixture({ id: 20, type: 1001, name: 'ali-media' }),
  ],
  [
    'OpenAI with a stored routing table',
    channelFixture({
      id: 23,
      type: 1,
      name: 'openai-routing',
      settings: JSON.stringify({
        upstream_protocols: ['chat'],
        channel_routing: {
          default: 'reject',
          routes: [
            {
              incoming_path: '/v1/chat/completions',
              mode: 'adapter',
              fallback_to_chat: true,
            },
          ],
          confirmed_at: 1765000000,
          confirmed_by: 1,
        },
        backend_only_key: 'keep',
      }),
    }),
  ],
  [
    'Ollama on the OpenAI-compatible chat API',
    channelFixture({
      id: 21,
      type: 4,
      name: 'ollama',
      base_url: 'http://ollama:11434',
      settings: JSON.stringify({ ollama_openai_chat: true }),
    }),
  ],
  [
    'multi-key polling, auto-disabled',
    channelFixture({
      id: 22,
      type: 1,
      name: 'multi',
      status: 3,
      channel_info: {
        is_multi_key: true,
        multi_key_size: 3,
        multi_key_polling_index: 0,
        multi_key_mode: 'polling',
      },
    }),
  ],
]

describe('channel editor golden payloads', () => {
  for (const [name, channel] of FIXTURES) {
    test(`unchanged save sends the data-layer payload: ${name}`, async () => {
      const user = userEvent.setup()
      const fake = installFakeApi({ channel })
      restore = fake.restore
      const expected = await expectedUnchangedUpdate(channel)

      renderDrawer({ currentRow: channel })
      await screen.findByDisplayValue(channel.name)
      await user.click(screen.getByRole('button', { name: 'Update Channel' }))

      await waitFor(() => assert.equal(fake.writes.length, 1))
      assert.equal(fake.writes[0].method, 'put')
      assert.equal(fake.writes[0].url, '/api/channel/')
      assert.deepEqual(fake.writes[0].body, expected)
    })
  }

  // The routing editor mounts with the routing tab; it must not write the
  // form on mount (an unchanged channel never gets a routing table).
  for (const index of [0, 2, 3, 8, 10]) {
    const [name, channel] = FIXTURES[index]
    test(`unchanged save after opening the routing tab: ${name}`, async () => {
      const user = userEvent.setup()
      const fake = installFakeApi({ channel })
      restore = fake.restore
      const expected = await expectedUnchangedUpdate(channel)

      renderDrawer({ currentRow: channel })
      await screen.findByDisplayValue(channel.name)
      await user.click(screen.getByRole('tab', { name: /^Routing & Mapping/ }))
      await screen.findAllByText('Routing Strategy')
      await user.click(screen.getByRole('button', { name: 'Update Channel' }))

      await waitFor(() => assert.equal(fake.writes.length, 1))
      assert.deepEqual(fake.writes[0].body, expected)
    })
  }

  test('backend-only setting keys survive an unchanged save', async () => {
    const user = userEvent.setup()
    const channel = FIXTURES[0][1]
    const fake = installFakeApi({ channel })
    restore = fake.restore

    renderDrawer({ currentRow: channel })
    await screen.findByDisplayValue(channel.name)
    await user.click(screen.getByRole('button', { name: 'Update Channel' }))

    await waitFor(() => assert.equal(fake.writes.length, 1))
    const body = fake.writes[0].body as { setting: string; settings: string }
    const setting = JSON.parse(body.setting)
    assert.equal(setting.content_host, 'https://cdn.example.com')
    assert.equal(setting.content_connections, 4)
    const settings = JSON.parse(body.settings)
    assert.equal(settings.backend_only_key, 'keep')
    // The retired routing keys are neither read nor rewritten (phase 8).
    assert.deepEqual(settings.upstream_protocols, ['chat', 'responses'])
    assert.equal(settings.upstream_protocols_confirmed_at, 123)
    assert.equal(settings.channel_routing, undefined)
    assert.equal(settings.supported_endpoint_types, undefined)
  })

  test('a retired advanced_custom survives an unchanged save untouched', async () => {
    const user = userEvent.setup()
    const channel = FIXTURES[2][1]
    const fake = installFakeApi({ channel })
    restore = fake.restore

    renderDrawer({ currentRow: channel })
    await screen.findByDisplayValue(channel.name)
    await user.click(screen.getByRole('button', { name: 'Update Channel' }))

    await waitFor(() => assert.equal(fake.writes.length, 1))
    const body = fake.writes[0].body as { settings: string }
    const settings = JSON.parse(body.settings)
    assert.deepEqual(
      settings.advanced_custom,
      JSON.parse(channel.settings ?? '{}').advanced_custom
    )
    assert.equal(settings.channel_routing, undefined)
  })
})
