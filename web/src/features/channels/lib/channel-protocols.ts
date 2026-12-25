// eflow: upstream protocol helpers.
// The governed entries of OpenAI / Anthropic channels are decided by the
// channel routing table (lib/channel-routing.ts); the retired
// upstream_protocols / rejected_protocols keys are no longer read.
import type { UpstreamProtocol } from '../types'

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
