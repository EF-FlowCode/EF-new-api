// Package routingfixture builds channel routing tables (settings.
// channel_routing) for tests. It is imported by tests only.
//
// ProtocolTable writes, as a stored table, what the routing editor's presets
// produce for an OpenAI / Anthropic channel described by its native and
// rejected governed protocols — the same table the pre-phase-8 read-time
// derivation built from upstream_protocols / rejected_protocols — so tests can
// keep describing channels by protocol states.
package routingfixture

import (
	"strings"

	"eflow.local/new-api/common"
	"eflow.local/new-api/constant"
	"eflow.local/new-api/dto"
)

func normalize(values []string) []string {
	seen := make(map[string]bool, len(values))
	for _, value := range values {
		value = strings.ToLower(strings.TrimSpace(value))
		if constant.IsUpstreamProtocol(value) {
			seen[value] = true
		}
	}
	result := make([]string, 0, len(seen))
	for _, protocol := range constant.GovernedUpstreamProtocols() {
		if seen[protocol] {
			result = append(result, protocol)
		}
	}
	return result
}

func contains(values []string, value string) bool {
	for _, v := range values {
		if v == value {
			return true
		}
	}
	return false
}

func routeAuth(protocol string) *dto.AdvancedCustomRouteAuth {
	if protocol == constant.UpstreamProtocolMessages {
		return &dto.AdvancedCustomRouteAuth{Type: dto.AdvancedCustomAuthTypeHeader, Name: "x-api-key", Value: "{api_key}"}
	}
	return &dto.AdvancedCustomRouteAuth{Type: dto.AdvancedCustomAuthTypeHeader, Name: "Authorization", Value: "Bearer {api_key}"}
}

// ProtocolTable is the table of an OpenAI (1) / Anthropic (14) channel whose
// governed entries are native, rejected or left to the fallback rules. Per
// entry P: native and forwarded unchanged by the type adaptor → adapter;
// other native → proxy P→P without converter; native entries carry
// fallback_to_chat when Chat is native; rejected → reject; otherwise with
// Chat native → proxy converting P to Chat; otherwise on Anthropic with
// Messages native → adapter (the Claude adaptor converts); otherwise reject.
// Without a native protocol, or on other types, the table is empty (type
// defaults).
func ProtocolTable(channelType int, native []string, rejected []string) *dto.ChannelRouting {
	routing := &dto.ChannelRouting{Default: dto.ChannelRoutingDefaultAdapter}
	native = normalize(native)
	if !constant.SupportsProtocolRouting(channelType) || len(native) == 0 {
		return routing
	}
	chatNative := contains(native, constant.UpstreamProtocolChat)
	for _, protocol := range constant.GovernedUpstreamProtocols() {
		path := constant.UpstreamProtocolRequestPath(protocol)
		var route dto.ChannelRoute
		switch {
		case contains(native, protocol):
			if forwarded, _ := constant.LegacyNativeUpstreamProtocol(channelType, protocol); forwarded {
				route = dto.ChannelRoute{AdvancedCustomRoute: dto.AdvancedCustomRoute{IncomingPath: path}, Mode: dto.ChannelRouteModeAdapter}
			} else {
				route = dto.ChannelRoute{AdvancedCustomRoute: dto.AdvancedCustomRoute{
					IncomingPath: path, UpstreamPath: path, Converter: dto.AdvancedCustomConverterNone, Auth: routeAuth(protocol),
				}, Mode: dto.ChannelRouteModeProxy}
			}
			route.FallbackToChat = chatNative
		case contains(normalize(rejected), protocol):
			route = dto.ChannelRoute{AdvancedCustomRoute: dto.AdvancedCustomRoute{IncomingPath: path}, Mode: dto.ChannelRouteModeReject}
		case protocol != constant.UpstreamProtocolChat && chatNative:
			route = dto.ChannelRoute{AdvancedCustomRoute: dto.ProtocolChatFallbackRoute(path, protocol), Mode: dto.ChannelRouteModeProxy}
		case channelType == constant.ChannelTypeAnthropic && protocol != constant.UpstreamProtocolMessages &&
			contains(native, constant.UpstreamProtocolMessages):
			route = dto.ChannelRoute{AdvancedCustomRoute: dto.AdvancedCustomRoute{IncomingPath: path}, Mode: dto.ChannelRouteModeAdapter}
		default:
			route = dto.ChannelRoute{AdvancedCustomRoute: dto.AdvancedCustomRoute{IncomingPath: path}, Mode: dto.ChannelRouteModeReject}
		}
		routing.Routes = append(routing.Routes, route)
	}
	return routing
}

// ProxyTable is the table of a Custom (8) channel serving only proxy routes:
// the reject default when a relay route exists, else adapter (model list /
// balance management routes only).
func ProxyTable(routes ...dto.AdvancedCustomRoute) *dto.ChannelRouting {
	routing := &dto.ChannelRouting{Default: dto.ChannelRoutingDefaultAdapter}
	config := dto.AdvancedCustomConfig{Routes: routes}
	if config.HasRelayRoutes() {
		routing.Default = dto.ChannelRoutingDefaultReject
	}
	for _, route := range routes {
		routing.Routes = append(routing.Routes, dto.ChannelRoute{AdvancedCustomRoute: route, Mode: dto.ChannelRouteModeProxy})
	}
	return routing
}

// SettingsJSON is a settings JSON object holding only routing.
func SettingsJSON(routing *dto.ChannelRouting) string {
	data, err := common.Marshal(dto.ChannelOtherSettings{ChannelRouting: routing})
	if err != nil {
		panic(err)
	}
	return string(data)
}
