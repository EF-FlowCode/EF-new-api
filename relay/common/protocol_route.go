package common

import (
	"eflow.local/new-api/common"
	"eflow.local/new-api/constant"
	"eflow.local/new-api/dto"
	"eflow.local/new-api/setting/model_setting"
	"github.com/gin-gonic/gin"
)

// eflow: unified channel routing on the relay side (settings.channel_routing).

const (
	ProtocolAttemptNative          = "native"
	ProtocolAttemptChatFallback    = "chat_fallback"
	ProtocolAttemptAdaptorFallback = "adaptor_fallback"
	// ProtocolAttemptConversion is a proxy route converting a governed entry
	// into a protocol other than Chat. Only a stored routing table can
	// produce it.
	ProtocolAttemptConversion = "conversion"
)

// applyChannelRouting decides how this attempt reaches the upstream from the
// channel's routing table (stored, or derived from the legacy fields):
//
//   - proxy routes relay through the Advanced Custom adaptor with that route;
//   - adapter routes keep the channel type's adaptor;
//   - reject routes never get here through channel selection; a pinned
//     request keeps the type adaptor (8 / 62 / 63: the Advanced Custom
//     adaptor, which reports the unsupported route).
//
// On channel types with an adaptor it also sets the protocol attempt mode of
// the governed entries (native / chat_fallback / adaptor_fallback), which the
// same-channel Chat fallback and the protocol log use, and switches
// conversions off under body pass-through. A requested fallback attempt
// (after a failed native attempt whose route allows it) converts Messages /
// Responses to Chat, and retries Chat through the type adaptor.
func (info *RelayInfo) applyChannelRouting(c *gin.Context, meta *ChannelMeta) {
	info.ProtocolAttemptMode = ""
	info.RouteProxy = false
	info.RouteFallbackToChat = false
	advancedCustomType := constant.SupportsAdvancedCustomRoutes(meta.ChannelType)
	if !advancedCustomType && !model_setting.GetGlobalSettings().ProtocolRouting.Enabled {
		return
	}
	routing, _ := dto.ResolveChannelRouting(meta.ChannelType, &meta.ChannelOtherSettings)
	requestPath := dto.CanonicalRelayPath(info.RequestURLPath)
	target := routing.Target(requestPath, info.OriginModelName)

	// A body-preserving proxy route may forward the client body unchanged
	// even when the channel-wide pass-through switch is off.
	if target.Mode == dto.ChannelRouteModeProxy && target.Route.PassThroughBodyEnabled &&
		target.Route.SupportsPassThroughBody() {
		meta.ChannelSetting.PassThroughBodyEnabled = true
	}

	if advancedCustomType {
		// Types 8 / 62 / 63 relay only through routes: the Advanced Custom
		// adaptor gets every proxy route and matches the request itself.
		config := routing.ProxyConfig()
		meta.ChannelOtherSettings.AdvancedCustom = config
		info.RouteProxy = target.Mode != dto.ChannelRouteModeAdapter
		if config != nil && config.HasRelayRoutes() {
			meta.SupportStreamOptions = true
		}
		return
	}

	protocol := constant.RequestPathUpstreamProtocol(requestPath)
	passThrough := model_setting.GetGlobalSettings().PassThroughRequestEnabled || meta.ChannelSetting.PassThroughBodyEnabled

	if common.GetContextKeyBool(c, constant.ContextKeyProtocolFallback) {
		if protocol == "" || target.Mode == dto.ChannelRouteModeReject || !target.Explicit ||
			!target.Route.FallbackToChat || passThrough {
			return
		}
		if protocol == constant.UpstreamProtocolChat {
			// The Chat entry falls back to the type adaptor's own handling.
			return
		}
		info.ProtocolAttemptMode = ProtocolAttemptChatFallback
		info.useRoute(meta, dto.ProtocolChatFallbackRoute(requestPath, protocol))
		return
	}

	switch target.Mode {
	case dto.ChannelRouteModeProxy:
		route := target.Route.AdvancedCustomRoute
		if route.SupportsPassThroughBody() {
			if protocol != "" {
				info.ProtocolAttemptMode = ProtocolAttemptNative
				info.RouteFallbackToChat = target.Route.FallbackToChat
			}
		} else {
			if passThrough {
				return
			}
			if protocol != "" {
				info.ProtocolAttemptMode = conversionAttemptMode(route.Converter)
			}
		}
		info.useRoute(meta, route)
	case dto.ChannelRouteModeAdapter:
		if !target.Explicit || protocol == "" {
			return
		}
		if native, known := constant.LegacyNativeUpstreamProtocol(meta.ChannelType, protocol); known && native {
			info.ProtocolAttemptMode = ProtocolAttemptNative
			info.RouteFallbackToChat = target.Route.FallbackToChat
			return
		}
		if passThrough {
			return
		}
		info.ProtocolAttemptMode = ProtocolAttemptAdaptorFallback
	}
}

// useRoute relays this attempt through a single proxy route.
func (info *RelayInfo) useRoute(meta *ChannelMeta, route dto.AdvancedCustomRoute) {
	meta.ChannelOtherSettings.AdvancedCustom = &dto.AdvancedCustomConfig{Routes: []dto.AdvancedCustomRoute{route}}
	meta.SupportStreamOptions = true
	info.RouteProxy = true
}

func conversionAttemptMode(converter string) string {
	switch converter {
	case dto.AdvancedCustomConverterAnthropicMessagesToOpenAIChatCompletions,
		dto.AdvancedCustomConverterOpenAIResponsesToOpenAIChatCompletions:
		return ProtocolAttemptChatFallback
	default:
		return ProtocolAttemptConversion
	}
}

// UsesRouteProxy reports whether this attempt relays through the Advanced
// Custom adaptor instead of the channel type's adaptor. InitChannelMeta
// decides it; for Advanced Custom types (8 / 62 / 63) it is also derived from
// the channel meta, so a RelayInfo built without InitChannelMeta agrees.
func (info *RelayInfo) UsesRouteProxy() bool {
	if info == nil || info.ChannelMeta == nil {
		return false
	}
	if info.RouteProxy {
		return true
	}
	if !constant.SupportsAdvancedCustomRoutes(info.ChannelType) {
		return false
	}
	routing, _ := dto.ResolveChannelRouting(info.ChannelType, &info.ChannelOtherSettings)
	return routing.Target(dto.CanonicalRelayPath(info.RequestURLPath), info.OriginModelName).Mode != dto.ChannelRouteModeAdapter
}
