package constant

// eflow: protocol routing.
//
// The governed entries (Chat Completions, Responses, Messages) of OpenAI /
// Anthropic channels are decided by the channel's routing table
// (settings.channel_routing): native first, then conversions such as the
// same-channel Chat fallback.

const (
	UpstreamProtocolMessages  = "messages"
	UpstreamProtocolChat      = "chat"
	UpstreamProtocolResponses = "responses"
)

// RequestPathUpstreamProtocol maps a canonical relay path to the protocol
// governed by protocol routing, or "" for paths outside its scope.
func RequestPathUpstreamProtocol(requestPath string) string {
	switch requestPath {
	case "/v1/messages":
		return UpstreamProtocolMessages
	case "/v1/chat/completions":
		return UpstreamProtocolChat
	case "/v1/responses":
		return UpstreamProtocolResponses
	default:
		return ""
	}
}

// UpstreamProtocolRequestPath is the inverse of RequestPathUpstreamProtocol:
// the canonical relay path of a governed protocol, or "".
func UpstreamProtocolRequestPath(protocol string) string {
	switch protocol {
	case UpstreamProtocolMessages:
		return "/v1/messages"
	case UpstreamProtocolChat:
		return "/v1/chat/completions"
	case UpstreamProtocolResponses:
		return "/v1/responses"
	default:
		return ""
	}
}

// GovernedUpstreamProtocols lists the governed protocols in canonical order.
func GovernedUpstreamProtocols() []string {
	return []string{UpstreamProtocolMessages, UpstreamProtocolChat, UpstreamProtocolResponses}
}

// IsUpstreamProtocol reports whether value names a governed protocol.
func IsUpstreamProtocol(value string) bool {
	switch value {
	case UpstreamProtocolMessages, UpstreamProtocolChat, UpstreamProtocolResponses:
		return true
	default:
		return false
	}
}

// SupportsProtocolRouting reports whether the type takes part in protocol
// probing and the routing presets. Only types whose upstream endpoints sit at
// base_url/v1/... are in scope; the others keep their adaptor-specific URL and
// auth handling.
func SupportsProtocolRouting(channelType int) bool {
	switch channelType {
	case ChannelTypeOpenAI, ChannelTypeAnthropic:
		return true
	default:
		return false
	}
}

// legacyNativeUpstreamProtocols lists the protocols each type's adaptor
// forwards without conversion. It orders native before converting channels
// and decides whether an adapter route keeps the request in its own protocol.
var legacyNativeUpstreamProtocols = map[int][]string{
	ChannelTypeOpenAI:    {UpstreamProtocolChat, UpstreamProtocolResponses},
	ChannelTypeAnthropic: {UpstreamProtocolMessages},
}

// LegacyNativeUpstreamProtocol reports whether the channel type's legacy
// adaptor forwards protocol unchanged. known is false for types without an
// entry, whose behavior is not reordered.
func LegacyNativeUpstreamProtocol(channelType int, protocol string) (native bool, known bool) {
	protocols, ok := legacyNativeUpstreamProtocols[channelType]
	if !ok {
		return false, false
	}
	for _, p := range protocols {
		if p == protocol {
			return true, true
		}
	}
	return false, true
}
