/*
 * eflow: DOM harness for the channel editor drawer. Network goes through a fake
 * axios adapter on the shared `api` instance (no module mocking): it serves the
 * channel, groups and models the drawer loads, and records every write.
 */
import type { ReactNode } from 'react'
import {
  AxiosError,
  AxiosHeaders,
  type AxiosAdapter,
  type InternalAxiosRequestConfig,
} from 'axios'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render } from '@testing-library/react'
import { api } from '@/lib/api'
import { channelFormSchema } from '../../../lib'
import {
  executeChannelMutation,
  hydrateChannelMutation,
  type ChannelMutationUpdatePayload,
} from '../../../lib/channel-mutation-workflow'
import type { Channel } from '../../../types'
import { ChannelsProvider } from '../../channels-provider'
import { ChannelMutateDrawer } from '../channel-mutate-drawer'

export type RecordedWrite = { method: string; url: string; body: unknown }

type Route = (config: InternalAxiosRequestConfig) => unknown

export function channelFixture(overrides: Partial<Channel>): Channel {
  return {
    id: 1,
    type: 1,
    key: '',
    openai_organization: '',
    test_model: '',
    status: 1,
    name: 'fixture',
    weight: 0,
    created_time: 0,
    test_time: 0,
    response_time: 0,
    base_url: '',
    other: '',
    balance: 0,
    balance_updated_time: 0,
    models: 'gpt-4o',
    group: 'default',
    used_quota: 0,
    model_mapping: '',
    status_code_mapping: '',
    priority: 0,
    auto_ban: 1,
    other_info: '',
    tag: '',
    setting: '',
    param_override: '',
    header_override: '',
    remark: '',
    max_input_tokens: 0,
    channel_info: {
      is_multi_key: false,
      multi_key_size: 0,
      multi_key_polling_index: 0,
      multi_key_mode: 'random',
    },
    settings: '{}',
    ...overrides,
  }
}

export function installFakeApi(options: {
  channel?: Channel
  channelLoadFails?: boolean
  routes?: Record<string, Route>
}) {
  const writes: RecordedWrite[] = []
  const previous = api.defaults.adapter
  const adapter: AxiosAdapter = async (config) => {
    const method = (config.method || 'get').toLowerCase()
    const url = config.url || ''
    const respond = (data: unknown) => ({
      data,
      status: 200,
      statusText: 'OK',
      headers: new AxiosHeaders(),
      config,
    })
    const custom = options.routes?.[`${method} ${url}`]
    if (custom) return respond(custom(config))
    if (method !== 'get') {
      writes.push({
        method,
        url,
        body:
          typeof config.data === 'string'
            ? JSON.parse(config.data)
            : config.data,
      })
      return respond({ success: true, message: '' })
    }
    if (options.channel && url === `/api/channel/${options.channel.id}`) {
      if (options.channelLoadFails) {
        throw new AxiosError('load failed', 'ERR_BAD_RESPONSE', config, null, {
          ...respond({ success: false, message: 'load failed' }),
          status: 500,
          statusText: 'Internal Server Error',
        })
      }
      return respond({ success: true, data: options.channel })
    }
    if (url === '/api/group/')
      return respond({ success: true, data: ['default', 'vip'] })
    if (url === '/api/channel/models') {
      return respond({
        success: true,
        data: [{ id: 'gpt-4o' }, { id: 'gpt-4o-mini' }],
      })
    }
    return respond({ success: true, data: null })
  }
  api.defaults.adapter = adapter
  return {
    writes,
    restore: () => {
      api.defaults.adapter = previous
    },
  }
}

export function renderDrawer(props: {
  currentRow?: Channel | null
  onOpenChange?: (open: boolean) => void
}) {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={queryClient}>
      <ChannelsProvider>{children}</ChannelsProvider>
    </QueryClientProvider>
  )
  return render(
    <ChannelMutateDrawer
      open
      onOpenChange={props.onOpenChange ?? (() => undefined)}
      currentRow={props.currentRow ?? null}
    />,
    { wrapper }
  )
}

/**
 * The update request the data layer alone produces for an unchanged channel:
 * hydrate, run the form schema like zodResolver, then executeChannelMutation.
 * The drawer must send exactly this body when nothing is edited.
 */
export async function expectedUnchangedUpdate(channel: Channel) {
  const hydration = hydrateChannelMutation(channel)
  const parsed = await channelFormSchema.parseAsync(hydration.formValues)
  let payload: ChannelMutationUpdatePayload | undefined
  const outcome = await executeChannelMutation(
    {
      formValues: parsed,
      baseline: hydration.baseline,
      target: {
        kind: 'update',
        channelId: channel.id,
        isMultiKey: channel.channel_info.is_multi_key === true,
      },
    },
    {
      confirmStatusCodeRisk: async () => {
        throw new Error('unexpected status code risk prompt')
      },
      confirmMissingModels: async () => {
        throw new Error('unexpected missing models prompt')
      },
      createChannel: async () => {
        throw new Error('unexpected create')
      },
      updateChannel: async (_id, body) => {
        payload = body
        return { success: true }
      },
      refreshChannels: () => undefined,
    }
  )
  if (outcome.status !== 'updated' || !payload) {
    throw new Error('data layer did not produce an update: ' + outcome.status)
  }
  // Same wire shape as updateChannel(): { id, ...payload }, through JSON.
  return JSON.parse(JSON.stringify({ id: channel.id, ...payload }))
}
