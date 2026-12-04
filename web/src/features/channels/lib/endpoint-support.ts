import {
  ADVANCED_CUSTOM_PRESET_REQUEST_ENDPOINTS,
  CHANNEL_TYPE_REQUEST_ENDPOINTS,
  CHANNEL_TYPE_SGLANG,
  CHANNEL_TYPE_VLLM,
  REQUEST_ENDPOINT_TYPE_OPTIONS,
} from '../constants'
import type { UpstreamProtocol } from '../types'
import {
  getAdvancedCustomEndpointType,
  getAdvancedCustomRelayRoutes,
} from './advanced-custom'
import {
  protocolRouteOutcome,
  protocolSelectionFromSettings,
  supportsProtocolRouting,
  UPSTREAM_PROTOCOLS,
  type ProtocolRouteOutcome,
} from './channel-protocols'

/**
 * Where a channel's inbound endpoint support comes from, mirroring
 * model.ChannelSupportsRequestPath:
 * - preset: vLLM / SGLang fixed Advanced Custom routes
 * - routes: Custom channel with Advanced Custom relay routes
 * - legacy-custom: Custom channel without relay routes (accepts everything)
 * - type: ordinary channel, derived from its type unless overridden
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

export function getChannelEndpointSupport(
  type: number,
  advancedCustom: string | undefined
): EndpointSupport {
  if (type === CHANNEL_TYPE_VLLM || type === CHANNEL_TYPE_SGLANG) {
    return {
      source: 'preset',
      endpoints: ADVANCED_CUSTOM_PRESET_REQUEST_ENDPOINTS,
    }
  }
  if (type === 8) {
    const routes = getAdvancedCustomRelayRoutes(advancedCustom)
    if (routes.length === 0) return { source: 'legacy-custom', endpoints: null }
    const endpoints: string[] = []
    for (const route of routes) {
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

/** Only ordinary channels honor the manual endpoint override. */
export function supportsEndpointOverride(type: number): boolean {
  return getChannelEndpointSupport(type, undefined).source === 'type'
}

/**
 * Inbound endpoints governed by protocol routing, mirroring
 * constant.RequestPathUpstreamProtocol. On OpenAI / Anthropic channels the
 * upstream protocol states (native / to Chat / not served) decide them, so the
 * manual override does not apply to them.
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

/** Whether the override leaves this endpoint to the protocol states. */
export function isGovernedEndpoint(type: number, endpoint: string): boolean {
  return supportsProtocolRouting(type) && GOVERNED_ENDPOINTS.includes(endpoint)
}

/** Governed endpoints the channel type's adaptor accepts on its own. */
function typeGovernedEndpoints(type: number): string[] {
  const endpoints = CHANNEL_TYPE_REQUEST_ENDPOINTS[type]
  return GOVERNED_ENDPOINTS.filter(
    (endpoint) => !endpoints || endpoints.includes(endpoint)
  )
}

/** Endpoint choices the manual override offers for the channel type. */
export function endpointOverrideOptions(
  type: number
): { value: string; label: string }[] {
  return REQUEST_ENDPOINT_TYPE_OPTIONS.filter(
    (option) => !isGovernedEndpoint(type, option.value)
  )
}

/** The override entries shown in the editor (governed ones are hidden). */
export function visibleEndpointOverride(
  type: number,
  stored: readonly string[] | undefined
): string[] {
  return (stored ?? []).filter(
    (endpoint) => !isGovernedEndpoint(type, endpoint)
  )
}

/**
 * The override list to store. On OpenAI / Anthropic channels the override
 * only limits the other endpoints: the governed endpoints the type accepts are
 * added back so the backend allow-list never blocks them (an undeclared
 * channel keeps its legacy behavior there; a declared one ignores them and
 * follows its protocol states). An override with no other endpoint is dropped.
 */
export function normalizeEndpointOverride(
  type: number,
  selected: readonly string[] | undefined
): string[] {
  const unique = Array.from(new Set(selected ?? []))
  if (!supportsProtocolRouting(type)) return unique
  const others = visibleEndpointOverride(type, unique)
  if (others.length === 0) return []
  return [...typeGovernedEndpoints(type), ...others]
}

/**
 * How the governed endpoints of an OpenAI / Anthropic channel are decided:
 * by its confirmed protocol states, or by the type's legacy behavior while no
 * protocol is confirmed. null for every other channel type.
 */
export type GovernedEndpointSummary =
  | { declared: false; endpoints: string[] }
  | { declared: true; outcomes: Record<UpstreamProtocol, ProtocolRouteOutcome> }

export function getGovernedEndpointSummary(
  type: number,
  settings: { upstream_protocols?: string[]; rejected_protocols?: string[] },
  passThrough: boolean
): GovernedEndpointSummary | null {
  if (!supportsProtocolRouting(type)) return null
  const selection = protocolSelectionFromSettings(settings)
  if (selection.native.length === 0) {
    return { declared: false, endpoints: typeGovernedEndpoints(type) }
  }
  const outcomes = {} as Record<UpstreamProtocol, ProtocolRouteOutcome>
  for (const protocol of UPSTREAM_PROTOCOLS) {
    outcomes[protocol] = protocolRouteOutcome(
      protocol,
      selection,
      passThrough,
      type
    )
  }
  return { declared: true, outcomes }
}

/** The endpoints the summary lists outside the governed ones. */
export function nonGovernedEndpoints(
  type: number,
  endpoints: string[] | null
): string[] | null {
  if (endpoints === null || !supportsProtocolRouting(type)) return endpoints
  return endpoints.filter((endpoint) => !isGovernedEndpoint(type, endpoint))
}

/**
 * Governed endpoints a stored override blocks on an OpenAI / Anthropic channel.
 * Such a legacy restriction only still applies while the channel has no
 * confirmed protocols, and saving from the editor removes it.
 */
export function legacyGovernedOverrideBlocks(
  type: number,
  stored: readonly string[] | undefined
): string[] {
  if (!supportsProtocolRouting(type)) return []
  const known = (stored ?? []).filter((endpoint) =>
    REQUEST_ENDPOINT_TYPE_OPTIONS.some((option) => option.value === endpoint)
  )
  if (known.length === 0) return []
  return typeGovernedEndpoints(type).filter(
    (endpoint) => !known.includes(endpoint)
  )
}
