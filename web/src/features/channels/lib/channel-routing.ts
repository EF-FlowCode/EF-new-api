// eflow: unified channel routing (settings.channel_routing), the editor side.
// Mirrors dto/channel_routing.go.
import { CHANNEL_TYPE_SGLANG, CHANNEL_TYPE_VLLM } from '../constants'
import type { UpstreamProtocol, UpstreamProtocolProbeResult } from '../types'
import {
  ADVANCED_CUSTOM_BALANCE_PATH,
  ADVANCED_CUSTOM_MODEL_LIST_PATH,
  isAdvancedCustomManagementPath,
  type AdvancedCustomRouteAuth,
} from './advanced-custom'
import { UPSTREAM_PROTOCOL_PATHS } from './channel-protocols'

export type ChannelRouteMode = 'adapter' | 'proxy' | 'reject'
export type ChannelRoutingDefault = 'adapter' | 'reject'

/** One route: the Advanced Custom route fields plus the routing mode. */
export type ChannelRoute = {
  incoming_path: string
  upstream_path?: string
  converter?: string
  models?: string[]
  auth?: AdvancedCustomRouteAuth
  pass_through_body_enabled?: boolean
  mode: ChannelRouteMode
  fallback_to_chat?: boolean
}

export type ChannelRouting = {
  default?: ChannelRoutingDefault
  routes?: ChannelRoute[]
  probe?: UpstreamProtocolProbeResult
  confirmed_at?: number
  confirmed_by?: number
}

export const CHANNEL_TYPE_OPENAI = 1
export const CHANNEL_TYPE_ANTHROPIC = 14
export const CHANNEL_TYPE_CUSTOM = 8

/** Governed entries in the order the backend derives them. */
export const GOVERNED_PROTOCOLS: UpstreamProtocol[] = [
  'messages',
  'chat',
  'responses',
]

const CHAT_PATH = UPSTREAM_PROTOCOL_PATHS.chat

/** Matches constant.SupportsAdvancedCustomRoutes: types without an adaptor. */
export function routesOnlyChannelType(type: number): boolean {
  return (
    type === 59 ||
    type === CHANNEL_TYPE_CUSTOM ||
    type === CHANNEL_TYPE_VLLM ||
    type === CHANNEL_TYPE_SGLANG
  )
}

/** vLLM / SGLang always relay through their built-in route preset. */
export function routingPresetFixed(type: number): boolean {
  return (
    type === 59 || type === CHANNEL_TYPE_VLLM || type === CHANNEL_TYPE_SGLANG
  )
}

/** Matches constant.LegacyNativeUpstreamProtocol (null: type not in the table). */
export function adaptorForwardsNatively(
  type: number,
  protocol: UpstreamProtocol
): boolean | null {
  if (type === CHANNEL_TYPE_OPENAI)
    return protocol === 'chat' || protocol === 'responses'
  if (type === CHANNEL_TYPE_ANTHROPIC) return protocol === 'messages'
  return null
}

export function protocolOfPath(path: string): UpstreamProtocol | null {
  const trimmed = path.trim()
  for (const protocol of GOVERNED_PROTOCOLS) {
    if (UPSTREAM_PROTOCOL_PATHS[protocol] === trimmed) return protocol
  }
  return null
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

/** The stored table, or null when the text is not a routing object. */
export function parseChannelRouting(text: string): ChannelRouting | null {
  if (!text.trim()) return null
  try {
    const parsed: unknown = JSON.parse(text)
    if (!isRecord(parsed)) return null
    if (parsed.routes !== undefined && !Array.isArray(parsed.routes))
      return null
    if (
      Array.isArray(parsed.routes) &&
      !parsed.routes.every(
        (route) => isRecord(route) && typeof route.incoming_path === 'string'
      )
    )
      return null
    return parsed as ChannelRouting
  } catch {
    return null
  }
}

export function stringifyChannelRouting(routing: ChannelRouting): string {
  return JSON.stringify(routing)
}

export function effectiveDefault(
  routing: ChannelRouting | null | undefined
): ChannelRoutingDefault {
  const value = (routing?.default ?? '').trim().toLowerCase()
  return value === '' || value === 'adapter' ? 'adapter' : 'reject'
}

// ---------------------------------------------------------------------------
// Route builders (dto.ProtocolNativeRoute / ProtocolChatFallbackRoute)
// ---------------------------------------------------------------------------

function protocolRouteAuth(
  protocol: UpstreamProtocol
): AdvancedCustomRouteAuth {
  return protocol === 'messages'
    ? { type: 'header', name: 'x-api-key', value: '{api_key}' }
    : { type: 'header', name: 'Authorization', value: 'Bearer {api_key}' }
}

function adapterRoute(path: string, fallback = false): ChannelRoute {
  const route: ChannelRoute = { incoming_path: path, mode: 'adapter' }
  if (fallback) route.fallback_to_chat = true
  return route
}

function rejectRoute(path: string): ChannelRoute {
  return { incoming_path: path, mode: 'reject' }
}

function proxyNativeRoute(protocol: UpstreamProtocol): ChannelRoute {
  const path = UPSTREAM_PROTOCOL_PATHS[protocol]
  return {
    incoming_path: path,
    upstream_path: path,
    converter: 'none',
    auth: protocolRouteAuth(protocol),
    mode: 'proxy',
  }
}

function chatFallbackRoute(protocol: UpstreamProtocol): ChannelRoute {
  return {
    incoming_path: UPSTREAM_PROTOCOL_PATHS[protocol],
    upstream_path: CHAT_PATH,
    converter:
      protocol === 'messages'
        ? 'anthropic_messages_to_openai_chat_completions'
        : 'openai_responses_to_openai_chat_completions',
    auth: protocolRouteAuth('chat'),
    mode: 'proxy',
  }
}

/** A native entry: the type adaptor when it forwards unchanged, else a proxy. */
function nativeRoute(
  type: number,
  protocol: UpstreamProtocol,
  fallback: boolean
): ChannelRoute {
  if (adaptorForwardsNatively(type, protocol)) {
    return adapterRoute(UPSTREAM_PROTOCOL_PATHS[protocol], fallback)
  }
  const route = proxyNativeRoute(protocol)
  if (fallback) route.fallback_to_chat = true
  return route
}

// ---------------------------------------------------------------------------
// Type defaults (dto.DefaultChannelRouting)
// ---------------------------------------------------------------------------

/**
 * The routing of a channel without a stored table: the type adaptor serves
 * what it can (no routes, adapter default). The retired upstream_protocols /
 * rejected_protocols / advanced_custom keys are never read. vLLM / SGLang use
 * a built-in preset the editor does not change, so an empty reject table
 * stands in for them.
 */
export function defaultChannelRouting(type: number): ChannelRouting {
  if (type === 59)
    return {
      default: 'reject',
      routes: ['chat', 'responses', 'messages']
        .map((p) => proxyNativeRoute(p as UpstreamProtocol))
        .concat({
          mode: 'proxy',
          incoming_path: '/v1/models',
          upstream_path: '/v1/models',
          converter: 'none',
        }),
    }
  if (routingPresetFixed(type)) return { default: 'reject', routes: [] }
  return { default: 'adapter', routes: [] }
}

/**
 * The routing table in a settings JSON object (or the table itself, as JSON
 * text or object); null when there is none.
 */
export function routingFromSettings(value: unknown): ChannelRouting | null {
  let candidate: unknown = value
  if (typeof value === 'string') {
    if (!value.trim()) return null
    try {
      candidate = JSON.parse(value) as unknown
    } catch {
      return null
    }
  }
  if (!isRecord(candidate)) return null
  const table = isRecord(candidate.channel_routing)
    ? candidate.channel_routing
    : 'routes' in candidate || 'default' in candidate
      ? candidate
      : null
  return table ? parseChannelRouting(JSON.stringify(table)) : null
}

// ---------------------------------------------------------------------------
// Presets
// ---------------------------------------------------------------------------

export type RoutingPreset =
  | 'all_native'
  | 'chat_responses_native'
  | 'chat_native'
  | 'messages_only'

type EntryChoice = 'native' | 'to_chat' | 'reject'

const PRESET_ENTRIES: Record<
  RoutingPreset,
  Record<UpstreamProtocol, EntryChoice>
> = {
  all_native: { messages: 'native', chat: 'native', responses: 'native' },
  chat_responses_native: {
    messages: 'to_chat',
    chat: 'native',
    responses: 'native',
  },
  chat_native: { messages: 'to_chat', chat: 'native', responses: 'to_chat' },
  messages_only: { messages: 'native', chat: 'reject', responses: 'reject' },
}

export const ROUTING_PRESETS: RoutingPreset[] = [
  'all_native',
  'chat_responses_native',
  'chat_native',
  'messages_only',
]

/** Presets apply to the types whose entries they describe. */
export function supportsRoutingPresets(type: number): boolean {
  return (
    type === CHANNEL_TYPE_OPENAI ||
    type === CHANNEL_TYPE_ANTHROPIC ||
    type === CHANNEL_TYPE_CUSTOM
  )
}

function presetRoute(
  type: number,
  protocol: UpstreamProtocol,
  choice: EntryChoice,
  chatNative: boolean
): ChannelRoute {
  const adaptorBacked = !routesOnlyChannelType(type)
  switch (choice) {
    case 'native':
      // Chat fallback stays on for native entries while Chat is native
      // (the behavior of the confirmed upstream protocols); routes-only types
      // have no adaptor to fall back with.
      return nativeRoute(type, protocol, adaptorBacked && chatNative)
    case 'to_chat':
      return chatFallbackRoute(protocol)
    default:
      return rejectRoute(UPSTREAM_PROTOCOL_PATHS[protocol])
  }
}

function isGovernedCatchAll(route: ChannelRoute): boolean {
  return (
    protocolOfPath(route.incoming_path) !== null &&
    (route.models ?? []).length === 0
  )
}

/**
 * The table with the three conversation entries replaced by the preset; any
 * other route (model-scoped routes, other paths, management routes) is kept.
 * Advanced Custom channels serve only their routes.
 */
export function applyRoutingPreset(
  routing: ChannelRouting,
  preset: RoutingPreset,
  type: number
): ChannelRouting {
  const entries = PRESET_ENTRIES[preset]
  const chatNative = entries.chat === 'native'
  const governed = GOVERNED_PROTOCOLS.map((protocol) =>
    presetRoute(type, protocol, entries[protocol], chatNative)
  )
  const others = (routing.routes ?? []).filter(
    (route) => !isGovernedCatchAll(route)
  )
  // Model-scoped routes of a path must precede its catch-all route.
  const scoped = others.filter((route) => protocolOfPath(route.incoming_path))
  const rest = others.filter((route) => !protocolOfPath(route.incoming_path))
  return {
    ...routing,
    default:
      type === CHANNEL_TYPE_CUSTOM ? 'reject' : (routing.default ?? 'adapter'),
    routes: [...scoped, ...governed, ...rest],
  }
}

function sameRoute(a: ChannelRoute, b: ChannelRoute): boolean {
  const normalize = (route: ChannelRoute) =>
    JSON.stringify({
      incoming_path: route.incoming_path.trim(),
      upstream_path: route.upstream_path?.trim() || '',
      converter:
        route.mode === 'proxy' ? route.converter?.trim() || 'none' : '',
      auth: route.auth ?? null,
      mode: route.mode,
      fallback_to_chat: route.fallback_to_chat === true,
      pass_through_body_enabled: route.pass_through_body_enabled === true,
    })
  return normalize(a) === normalize(b)
}

/** The preset the table's three conversation entries match, if any. */
export function matchingRoutingPreset(
  routing: ChannelRouting,
  type: number
): RoutingPreset | null {
  const catchAll = (protocol: UpstreamProtocol) =>
    (routing.routes ?? []).find(
      (route) =>
        route.incoming_path.trim() === UPSTREAM_PROTOCOL_PATHS[protocol] &&
        (route.models ?? []).length === 0
    )
  for (const preset of ROUTING_PRESETS) {
    const expected = applyRoutingPreset(routing, preset, type)
    const matches = GOVERNED_PROTOCOLS.every((protocol) => {
      const actual = catchAll(protocol)
      const wanted = (expected.routes ?? []).find(
        (route) =>
          route.incoming_path === UPSTREAM_PROTOCOL_PATHS[protocol] &&
          (route.models ?? []).length === 0
      )
      return actual && wanted && sameRoute(actual, wanted)
    })
    if (matches) return preset
  }
  return null
}

/** The preset the probe verdicts point to ("supported" entries native). */
export function recommendRoutingPreset(
  probe: UpstreamProtocolProbeResult | undefined
): RoutingPreset | null {
  if (!probe) return null
  const supported = new Set(
    probe.items
      .filter((item) => item.verdict === 'supported')
      .map((item) => item.protocol)
  )
  const has = (protocol: UpstreamProtocol) => supported.has(protocol)
  if (has('messages') && has('chat') && has('responses')) return 'all_native'
  if (has('chat') && has('responses')) return 'chat_responses_native'
  if (has('chat')) return 'chat_native'
  if (has('messages')) return 'messages_only'
  return null
}

// ---------------------------------------------------------------------------
// Editing helpers
// ---------------------------------------------------------------------------

/** Whether fallback_to_chat can be set on the route (dto Validate). */
export function routeAllowsChatFallback(
  type: number,
  route: ChannelRoute
): boolean {
  return (
    !routesOnlyChannelType(type) &&
    route.mode !== 'reject' &&
    protocolOfPath(route.incoming_path) !== null
  )
}

/** A route switched to another mode, keeping what still applies. */
export function changeRouteMode(
  route: ChannelRoute,
  mode: ChannelRouteMode,
  type: number
): ChannelRoute {
  const base: ChannelRoute = {
    incoming_path: route.incoming_path,
    ...(route.models?.length ? { models: route.models } : {}),
    mode,
  }
  if (mode === 'proxy') {
    base.upstream_path = route.upstream_path || route.incoming_path
    base.converter = route.converter || 'none'
    if (route.auth) base.auth = route.auth
  }
  if (route.fallback_to_chat && routeAllowsChatFallback(type, base))
    base.fallback_to_chat = true
  return base
}

/** The relay (non-management) routes and the management upstream paths. */
export function splitManagementRoutes(routes: ChannelRoute[]): {
  relay: ChannelRoute[]
  modelListPath: string
  balancePath: string
} {
  const find = (path: string) =>
    routes.find((route) => route.incoming_path.trim() === path)
  return {
    relay: routes.filter(
      (route) => !isAdvancedCustomManagementPath(route.incoming_path)
    ),
    modelListPath: find(ADVANCED_CUSTOM_MODEL_LIST_PATH)?.upstream_path ?? '',
    balancePath: find(ADVANCED_CUSTOM_BALANCE_PATH)?.upstream_path ?? '',
  }
}

/** Sets (or, with an empty upstream path, removes) a management route. */
export function setManagementRoute(
  routes: ChannelRoute[],
  path: string,
  upstream: string
): ChannelRoute[] {
  const index = routes.findIndex((route) => route.incoming_path.trim() === path)
  if (!upstream.trim()) {
    return index < 0 ? routes : routes.filter((_, i) => i !== index)
  }
  const existing = index >= 0 ? routes[index] : undefined
  const next: ChannelRoute = {
    incoming_path: path,
    upstream_path: upstream,
    converter: 'none',
    ...(existing?.auth ? { auth: existing.auth } : {}),
    mode: 'proxy',
  }
  if (index < 0) return [...routes, next]
  return routes.map((route, i) => (i === index ? next : route))
}

export const ROUTING_VALIDATION_MESSAGES = {
  INVALID: 'The routing table must be a JSON object with a routes list',
  INCOMING_PATH:
    'Each route needs an incoming path that starts with / and has no query',
  UPSTREAM_PATH: 'Proxy routes need an upstream path',
  MANAGEMENT: 'Model list and balance routes must be proxy routes',
  FALLBACK:
    'Chat fallback needs a served Chat, Responses or Messages entry on a channel type with an adapter',
} as const

/**
 * Client-side checks of an edited table (a message key, or null); the backend
 * validates the table fully on save.
 */
export function validateChannelRouting(
  routing: ChannelRouting,
  type: number
): string | null {
  for (const route of routing.routes ?? []) {
    const path = route.incoming_path.trim()
    if (!path.startsWith('/') || path.includes('?'))
      return ROUTING_VALIDATION_MESSAGES.INCOMING_PATH
    if (route.mode === 'proxy' && !route.upstream_path?.trim())
      return ROUTING_VALIDATION_MESSAGES.UPSTREAM_PATH
    if (
      route.mode !== 'proxy' &&
      isAdvancedCustomManagementPath(route.incoming_path)
    )
      return ROUTING_VALIDATION_MESSAGES.MANAGEMENT
    if (route.fallback_to_chat && !routeAllowsChatFallback(type, route))
      return ROUTING_VALIDATION_MESSAGES.FALLBACK
  }
  return null
}
