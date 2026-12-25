import {
  ADVANCED_CUSTOM_PRESET_REQUEST_ENDPOINTS,
  CHANNEL_TYPE_REQUEST_ENDPOINTS,
  CHANNEL_TYPE_SGLANG,
  CHANNEL_TYPE_VLLM,
} from '../constants'
import type { UpstreamProtocol } from '../types'
import {
  getAdvancedCustomEndpointType,
  isAdvancedCustomManagementPath,
} from './advanced-custom'
import {
  supportsProtocolRouting,
  UPSTREAM_PROTOCOLS,
} from './channel-protocols'
import { effectiveDefault, routingFromSettings } from './channel-routing'

/**
 * Where a channel's inbound endpoint support comes from, mirroring
 * model.ChannelSupportsRequestPath:
 * - preset: vLLM / SGLang fixed Advanced Custom routes
 * - routes: Custom channel whose routing table serves only its routes
 * - legacy-custom: Custom channel without such a table (accepts everything)
 * - type: ordinary channel, derived from its type
 */
export type EndpointSupportSource =
  | 'preset'
  | 'routes'
  | 'legacy-custom'
  | 'type'

export type EndpointSupport = {
  source: EndpointSupportSource
  /** Derived endpoint types; null means every endpoint is accepted. */
  endpoints: string[] | null
}

/**
 * routing is the channel's routing table (JSON text or object, or a settings
 * object holding one); the retired advanced_custom key is not read.
 */
export function getChannelEndpointSupport(
  type: number,
  routing: unknown
): EndpointSupport {
  if (type === CHANNEL_TYPE_VLLM || type === CHANNEL_TYPE_SGLANG) {
    return {
      source: 'preset',
      endpoints: ADVANCED_CUSTOM_PRESET_REQUEST_ENDPOINTS,
    }
  }
  if (type === 59 && !routingFromSettings(routing))
    return {
      source: 'routes',
      endpoints: ['openai', 'openai-response', 'anthropic'],
    }
  if (type === 8 || type === 59) {
    const table = routingFromSettings(routing)
    if (!table || effectiveDefault(table) !== 'reject')
      return { source: 'legacy-custom', endpoints: null }
    const endpoints: string[] = []
    for (const route of table.routes ?? []) {
      if (route.mode === 'reject') continue
      if (isAdvancedCustomManagementPath(route.incoming_path)) continue
      const endpoint = getAdvancedCustomEndpointType(route.incoming_path)
      if (endpoint && !endpoints.includes(endpoint)) endpoints.push(endpoint)
    }
    return { source: 'routes', endpoints }
  }
  return {
    source: 'type',
    endpoints: CHANNEL_TYPE_REQUEST_ENDPOINTS[type] ?? null,
  }
}

/**
 * Inbound endpoints governed by protocol routing, mirroring
 * constant.RequestPathUpstreamProtocol. On OpenAI / Anthropic channels the
 * upstream protocol states (native / to Chat / not served) decide them.
 */
export const PROTOCOL_ENDPOINTS: Readonly<Record<UpstreamProtocol, string>> = {
  messages: 'anthropic',
  chat: 'openai',
  responses: 'openai-response',
}

/** Governed endpoints in display order (Messages, Chat, Responses). */
export const GOVERNED_ENDPOINTS = UPSTREAM_PROTOCOLS.map(
  (protocol) => PROTOCOL_ENDPOINTS[protocol]
)

/** Whether the protocol states decide this endpoint on the channel type. */
export function isGovernedEndpoint(type: number, endpoint: string): boolean {
  return supportsProtocolRouting(type) && GOVERNED_ENDPOINTS.includes(endpoint)
}

/** The endpoints the summary lists outside the governed ones. */
export function nonGovernedEndpoints(
  type: number,
  endpoints: string[] | null
): string[] | null {
  if (endpoints === null || !supportsProtocolRouting(type)) return endpoints
  return endpoints.filter((endpoint) => !isGovernedEndpoint(type, endpoint))
}
