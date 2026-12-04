// eflow: protocol routing helpers.
import type { UpstreamProtocol, UpstreamProtocolProbeResult } from '../types'

export const UPSTREAM_PROTOCOLS: UpstreamProtocol[] = [
  'messages',
  'chat',
  'responses',
]

export const UPSTREAM_PROTOCOL_PATHS: Record<UpstreamProtocol, string> = {
  messages: '/v1/messages',
  chat: '/v1/chat/completions',
  responses: '/v1/responses',
}

// Matches constant.SupportsProtocolRouting: OpenAI (1) and Anthropic (14).
const PROTOCOL_ROUTING_TYPES = new Set([1, 14])

export function supportsProtocolRouting(type: number): boolean {
  return PROTOCOL_ROUTING_TYPES.has(type)
}

export function normalizeUpstreamProtocols(
  values: readonly string[] | undefined
): UpstreamProtocol[] {
  const set = new Set(values ?? [])
  return UPSTREAM_PROTOCOLS.filter((protocol) => set.has(protocol))
}

/** Protocols pre-checked in the confirm dialog: only probe verdict "supported". */
export function defaultProtocolSelection(
  probe: UpstreamProtocolProbeResult | undefined
): UpstreamProtocol[] {
  if (!probe) return []
  return normalizeUpstreamProtocols(
    probe.items
      .filter((item) => item.verdict === 'supported')
      .map((item) => item.protocol)
  )
}

/**
 * Stored protocol states, mirroring dto.ChannelOtherSettings: `native` is
 * upstream_protocols, `rejected` is rejected_protocols. A governed protocol in
 * neither list follows the fallback rules. Without any native protocol the
 * channel is undeclared and keeps the legacy behavior.
 */
export type ProtocolSelection = {
  native: readonly UpstreamProtocol[]
  rejected: readonly UpstreamProtocol[]
}

/** Matches dto.NormalizeRejectedProtocols. */
export function normalizeProtocolSelection(
  native: readonly string[] | undefined,
  rejected: readonly string[] | undefined
): ProtocolSelection {
  const nativeList = normalizeUpstreamProtocols(native)
  if (nativeList.length === 0) return { native: [], rejected: [] }
  return {
    native: nativeList,
    rejected: normalizeUpstreamProtocols(rejected).filter(
      (protocol) => !nativeList.includes(protocol)
    ),
  }
}

export function protocolSelectionFromSettings(settings: {
  upstream_protocols?: readonly string[]
  rejected_protocols?: readonly string[]
}): ProtocolSelection {
  return normalizeProtocolSelection(
    settings.upstream_protocols,
    settings.rejected_protocols
  )
}

export type ProtocolRouteOutcome =
  | 'native'
  | 'chat_fallback'
  | 'messages_fallback'
  | 'rejected'

// Matches constant.LegacyConversionUpstreamProtocol: without Chat, an Anthropic
// channel's own adaptor converts Chat requests to Messages (never Responses).
const ANTHROPIC_CHANNEL_TYPE = 14

/** How a request on the given inbound protocol will reach the upstream. */
export function protocolRouteOutcome(
  protocol: UpstreamProtocol,
  selection: ProtocolSelection,
  passThrough: boolean,
  channelType?: number
): ProtocolRouteOutcome {
  const { native, rejected } = selection
  if (native.includes(protocol)) return 'native'
  if (rejected.includes(protocol)) return 'rejected'
  if (passThrough) return 'rejected'
  if (protocol !== 'chat' && native.includes('chat')) return 'chat_fallback'
  if (
    channelType === ANTHROPIC_CHANNEL_TYPE &&
    protocol === 'chat' &&
    native.includes('messages')
  ) {
    return 'messages_fallback'
  }
  return 'rejected'
}

export type ProtocolChange = {
  protocol: UpstreamProtocol
  before: ProtocolRouteOutcome | 'legacy'
  after: ProtocolRouteOutcome | 'legacy'
}

/** Per-inbound-protocol differences between the saved and the new selection. */
export function describeProtocolChanges(
  current: ProtocolSelection,
  next: ProtocolSelection,
  passThrough: boolean,
  channelType?: number
): ProtocolChange[] {
  const outcome = (
    selection: ProtocolSelection,
    p: UpstreamProtocol
  ): ProtocolRouteOutcome | 'legacy' =>
    selection.native.length === 0
      ? 'legacy'
      : protocolRouteOutcome(p, selection, passThrough, channelType)
  return UPSTREAM_PROTOCOLS.map((protocol) => ({
    protocol,
    before: outcome(current, protocol),
    after: outcome(next, protocol),
  })).filter((change) => change.before !== change.after)
}

// ---------------------------------------------------------------------------
// Three-state editing: 原生 (native) / 转 Chat (fallback) / 不接 (reject)
// ---------------------------------------------------------------------------

export type ProtocolState = 'native' | 'fallback' | 'reject'

export type ProtocolStates = Record<UpstreamProtocol, ProtocolState>

/** Editable states of a stored selection; undeclared protocols start as fallback. */
export function protocolStatesFromSelection(
  selection: ProtocolSelection
): ProtocolStates {
  const state = (protocol: UpstreamProtocol): ProtocolState =>
    selection.native.includes(protocol)
      ? 'native'
      : selection.rejected.includes(protocol)
        ? 'reject'
        : 'fallback'
  return {
    messages: state('messages'),
    chat: state('chat'),
    responses: state('responses'),
  }
}

/**
 * What the fallback state means for a protocol: Messages and Responses fall
 * back to Chat; Chat itself can only be converted to Messages by the Anthropic
 * adaptor. `none` means the fallback state does not exist for this protocol.
 */
export function protocolFallbackKind(
  protocol: UpstreamProtocol,
  channelType: number
): 'chat' | 'messages' | 'none' {
  if (protocol !== 'chat') return 'chat'
  return channelType === ANTHROPIC_CHANNEL_TYPE ? 'messages' : 'none'
}

export type ProtocolFallbackBlock =
  | 'pass_through'
  | 'chat_not_native'
  | 'messages_not_native'
  | 'not_applicable'

/** Why the fallback state is unavailable, or null when it can be chosen. */
export function protocolFallbackBlock(
  protocol: UpstreamProtocol,
  states: ProtocolStates,
  passThrough: boolean,
  channelType: number
): ProtocolFallbackBlock | null {
  const kind = protocolFallbackKind(protocol, channelType)
  if (kind === 'none') return 'not_applicable'
  if (passThrough) return 'pass_through'
  if (kind === 'chat' && states.chat !== 'native') return 'chat_not_native'
  if (kind === 'messages' && states.messages !== 'native') {
    return 'messages_not_native'
  }
  return null
}

/**
 * Effective states: a fallback choice that cannot apply becomes reject, so the
 * dialog shows (and saves) what routing will actually do. Only fallback states
 * change, so availability is evaluated against the unchanged native ones.
 */
export function resolveProtocolStates(
  states: ProtocolStates,
  passThrough: boolean,
  channelType: number
): ProtocolStates {
  const resolved = { ...states }
  for (const protocol of UPSTREAM_PROTOCOLS) {
    if (
      states[protocol] === 'fallback' &&
      protocolFallbackBlock(protocol, states, passThrough, channelType)
    ) {
      resolved[protocol] = 'reject'
    }
  }
  return resolved
}

/** The selection to store for the effective states. */
export function protocolStatesToSelection(
  states: ProtocolStates,
  passThrough: boolean,
  channelType: number
): ProtocolSelection {
  const resolved = resolveProtocolStates(states, passThrough, channelType)
  return normalizeProtocolSelection(
    UPSTREAM_PROTOCOLS.filter((p) => resolved[p] === 'native'),
    UPSTREAM_PROTOCOLS.filter((p) => resolved[p] === 'reject')
  )
}
