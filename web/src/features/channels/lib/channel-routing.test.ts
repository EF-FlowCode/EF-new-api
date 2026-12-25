import assert from 'node:assert/strict'
import { describe, test } from 'node:test'
import {
  applyRoutingPreset,
  changeRouteMode,
  defaultChannelRouting,
  matchingRoutingPreset,
  parseChannelRouting,
  recommendRoutingPreset,
  routingFromSettings,
  setManagementRoute,
  validateChannelRouting,
  type ChannelRoute,
  type ChannelRouting,
} from './channel-routing'

/** mode:converter:fallback per route, like the Go production shape test. */
function shape(routing: ChannelRouting): string[] {
  return (routing.routes ?? []).map(
    (route) =>
      `${route.incoming_path}:${route.mode}:${route.mode === 'proxy' ? route.converter : ''}:${route.fallback_to_chat === true}`
  )
}

describe('channel routing without a stored table', () => {
  test('Sub2API starts with three native protocols and model discovery only', () => {
    const r = defaultChannelRouting(59)
    assert.equal(r.default, 'reject')
    assert.deepEqual(
      r.routes?.map((x) => x.incoming_path),
      ['/v1/chat/completions', '/v1/responses', '/v1/messages', '/v1/models']
    )
    assert.ok(
      r.routes?.every(
        (x) => x.incoming_path === x.upstream_path && x.converter === 'none'
      )
    )
  })
  // Mirrors dto.TestDefaultChannelRoutingIgnoresRetiredKeys.
  test('every type follows its defaults; vLLM / SGLang show their preset', () => {
    for (const type of [1, 8, 14, 24]) {
      assert.deepEqual(defaultChannelRouting(type), {
        default: 'adapter',
        routes: [],
      })
    }
    assert.deepEqual(defaultChannelRouting(62), {
      default: 'reject',
      routes: [],
    })
  })

  test('reads the table from settings, never the retired keys', () => {
    const table = {
      default: 'reject',
      routes: [{ incoming_path: '/v1/chat/completions', mode: 'adapter' }],
    }
    assert.deepEqual(
      routingFromSettings(
        JSON.stringify({ upstream_protocols: ['chat'], channel_routing: table })
      ),
      table
    )
    assert.deepEqual(routingFromSettings(JSON.stringify(table)), table)
    assert.equal(
      routingFromSettings(
        JSON.stringify({
          upstream_protocols: ['chat'],
          advanced_custom: {
            advanced_routes: [
              { incoming_path: '/v1/models', upstream_path: '/m' },
            ],
          },
        })
      ),
      null
    )
    assert.equal(routingFromSettings(''), null)
    assert.equal(routingFromSettings('not json'), null)
  })
})

describe('routing presets', () => {
  test('OpenAI presets keep adapter entries and proxy the rest', () => {
    const base: ChannelRouting = { default: 'adapter', routes: [] }
    const all = applyRoutingPreset(base, 'all_native', 1)
    assert.deepEqual(shape(all), [
      '/v1/messages:proxy:none:true',
      '/v1/chat/completions:adapter::true',
      '/v1/responses:adapter::true',
    ])
    assert.deepEqual(all.routes?.[0].auth, {
      type: 'header',
      name: 'x-api-key',
      value: '{api_key}',
    })
    assert.deepEqual(shape(applyRoutingPreset(base, 'chat_native', 1)), [
      '/v1/messages:proxy:anthropic_messages_to_openai_chat_completions:false',
      '/v1/chat/completions:adapter::true',
      '/v1/responses:proxy:openai_responses_to_openai_chat_completions:false',
    ])
    assert.deepEqual(shape(applyRoutingPreset(base, 'messages_only', 1)), [
      '/v1/messages:proxy:none:false',
      '/v1/chat/completions:reject::false',
      '/v1/responses:reject::false',
    ])
    assert.equal(matchingRoutingPreset(all, 1), 'all_native')
  })

  test('Anthropic presets: Messages through the adapter', () => {
    const routing = applyRoutingPreset(
      { default: 'adapter' },
      'messages_only',
      14
    )
    assert.deepEqual(shape(routing), [
      '/v1/messages:adapter::false',
      '/v1/chat/completions:reject::false',
      '/v1/responses:reject::false',
    ])
    assert.deepEqual(
      shape(
        applyRoutingPreset({ default: 'adapter' }, 'chat_responses_native', 14)
      ),
      [
        '/v1/messages:proxy:anthropic_messages_to_openai_chat_completions:false',
        '/v1/chat/completions:proxy:none:true',
        '/v1/responses:proxy:none:true',
      ]
    )
    // The production shape of a messages + chat Anthropic channel is no preset.
    const messagesAndChat: ChannelRouting = {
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
          mode: 'proxy',
          fallback_to_chat: true,
        },
        {
          incoming_path: '/v1/responses',
          upstream_path: '/v1/chat/completions',
          converter: 'openai_responses_to_openai_chat_completions',
          mode: 'proxy',
        },
      ],
    }
    assert.equal(matchingRoutingPreset(messagesAndChat, 14), null)
    // ...but the chat + responses OpenAI shape matches one.
    assert.equal(
      matchingRoutingPreset(
        applyRoutingPreset({ default: 'adapter' }, 'chat_responses_native', 1),
        1
      ),
      'chat_responses_native'
    )
  })

  test('Custom presets proxy every entry, keep other routes and reject the rest', () => {
    const routing = applyRoutingPreset(
      {
        default: 'adapter',
        routes: [
          { incoming_path: '/v1/models', upstream_path: '/m', mode: 'proxy' },
          {
            incoming_path: '/v1/chat/completions',
            upstream_path: '/special',
            models: ['special'],
            mode: 'proxy',
          },
          {
            incoming_path: '/v1/chat/completions',
            upstream_path: '/old',
            mode: 'proxy',
          },
        ],
      },
      'all_native',
      8
    )
    assert.equal(routing.default, 'reject')
    assert.deepEqual(
      routing.routes?.map(
        (route) =>
          `${route.incoming_path}:${route.upstream_path}:${route.fallback_to_chat === true}`
      ),
      [
        '/v1/chat/completions:/special:false',
        '/v1/messages:/v1/messages:false',
        '/v1/chat/completions:/v1/chat/completions:false',
        '/v1/responses:/v1/responses:false',
        '/v1/models:/m:false',
      ]
    )
  })

  test('recommends the preset the probe verdicts describe', () => {
    const probe = (...supported: Array<'messages' | 'chat' | 'responses'>) => ({
      probed_at: 1,
      model: 'm',
      items: (['messages', 'chat', 'responses'] as const).map((protocol) => ({
        protocol,
        verdict: supported.includes(protocol)
          ? ('supported' as const)
          : ('unknown' as const),
        traffic_count: 0,
      })),
    })
    assert.equal(
      recommendRoutingPreset(probe('messages', 'chat', 'responses')),
      'all_native'
    )
    assert.equal(
      recommendRoutingPreset(probe('chat', 'responses')),
      'chat_responses_native'
    )
    assert.equal(recommendRoutingPreset(probe('chat')), 'chat_native')
    assert.equal(recommendRoutingPreset(probe('messages')), 'messages_only')
    assert.equal(recommendRoutingPreset(probe()), null)
    assert.equal(recommendRoutingPreset(undefined), null)
  })
})

describe('routing editing helpers', () => {
  test('switching modes keeps what still applies', () => {
    const native: ChannelRoute = {
      incoming_path: '/v1/chat/completions',
      mode: 'adapter',
      fallback_to_chat: true,
      models: ['a'],
    }
    assert.deepEqual(changeRouteMode(native, 'proxy', 1), {
      incoming_path: '/v1/chat/completions',
      models: ['a'],
      mode: 'proxy',
      upstream_path: '/v1/chat/completions',
      converter: 'none',
      fallback_to_chat: true,
    })
    assert.deepEqual(changeRouteMode(native, 'reject', 1), {
      incoming_path: '/v1/chat/completions',
      models: ['a'],
      mode: 'reject',
    })
    // Routes-only types have no adapter to fall back with.
    assert.equal(
      changeRouteMode(native, 'proxy', 8).fallback_to_chat,
      undefined
    )
  })

  test('management routes are set and removed by upstream path', () => {
    const routes = setManagementRoute([], '/v1/models', '/m')
    assert.deepEqual(routes, [
      {
        incoming_path: '/v1/models',
        upstream_path: '/m',
        converter: 'none',
        mode: 'proxy',
      },
    ])
    assert.deepEqual(setManagementRoute(routes, '/v1/models', ''), [])
  })

  test('validates tables before saving', () => {
    assert.equal(parseChannelRouting('[]'), null)
    assert.equal(parseChannelRouting('{"routes":"x"}'), null)
    assert.deepEqual(parseChannelRouting('{"default":"reject"}'), {
      default: 'reject',
    })
    assert.equal(
      validateChannelRouting(
        { routes: [{ incoming_path: 'v1/x', mode: 'reject' }] },
        1
      ),
      'Each route needs an incoming path that starts with / and has no query'
    )
    assert.equal(
      validateChannelRouting(
        { routes: [{ incoming_path: '/v1/x', mode: 'proxy' }] },
        1
      ),
      'Proxy routes need an upstream path'
    )
    assert.equal(
      validateChannelRouting(
        {
          routes: [
            {
              incoming_path: '/v1/chat/completions',
              upstream_path: '/c',
              mode: 'proxy',
              fallback_to_chat: true,
            },
          ],
        },
        8
      ),
      'Chat fallback needs a served Chat, Responses or Messages entry on a channel type with an adapter'
    )
    assert.equal(
      validateChannelRouting(
        applyRoutingPreset({ default: 'adapter' }, 'all_native', 1),
        1
      ),
      null
    )
  })
})
