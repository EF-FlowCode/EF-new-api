package model

import (
	"strings"
	"sync"

	"eflow.local/new-api/constant"
	"eflow.local/new-api/dto"
	"eflow.local/new-api/setting/model_setting"
)

// eflow: unified channel routing on the selection side (settings.
// channel_routing).

// channelRoutingEntry caches the routing derived from one settings value.
type channelRoutingEntry struct {
	channelType int
	settings    string
	routing     *dto.ChannelRouting
	stored      bool
}

// channelRoutingCache maps channel ID to its derived routing so channel
// selection does not parse settings for every candidate of every request. An
// entry is reused only while the channel type and settings JSON are unchanged.
var channelRoutingCache sync.Map

// pruneChannelRoutingCache drops the tables of channels that no longer exist
// after a channel cache reload; changed channels are re-derived on next use.
func pruneChannelRoutingCache(channels map[int]*Channel) {
	channelRoutingCache.Range(func(key, _ any) bool {
		if _, ok := channels[key.(int)]; !ok {
			channelRoutingCache.Delete(key)
		}
		return true
	})
}

// GetChannelRouting returns the routing that governs the channel: the stored
// channel_routing, or the type defaults. stored reports which. The result is
// shared and must not be modified.
func (channel *Channel) GetChannelRouting() (routing *dto.ChannelRouting, stored bool) {
	if channel == nil {
		return dto.DefaultChannelRouting(0, nil), false
	}
	raw := channel.OtherSettings
	if channel.Id > 0 {
		if cached, ok := channelRoutingCache.Load(channel.Id); ok {
			entry := cached.(*channelRoutingEntry)
			if entry.channelType == channel.Type && entry.settings == raw {
				return entry.routing, entry.stored
			}
		}
	}
	settings := channel.GetOtherSettings()
	routing, stored = dto.ResolveChannelRouting(channel.Type, &settings)
	if channel.Id > 0 {
		channelRoutingCache.Store(channel.Id, &channelRoutingEntry{
			channelType: channel.Type,
			settings:    raw,
			routing:     routing,
			stored:      stored,
		})
	}
	return routing, stored
}

// ChannelProxyConfig returns the channel's proxy routes as the Advanced Custom
// configuration the management features of types 8 / 62 / 63 consume (model
// list, balance; callers check the type), or nil without proxy routes. It
// reads the routing table (62 / 63: the fixed preset); the retired
// advanced_custom key is never read.
func ChannelProxyConfig(channel *Channel) *dto.AdvancedCustomConfig {
	if channel == nil {
		return nil
	}
	routing, _ := channel.GetChannelRouting()
	return routing.ProxyConfig()
}

// routingGovernsChannel reports whether the routing table applies. The global
// protocol routing switch returns channel types with an adaptor to plain
// adaptor behavior; Advanced Custom types (8 / 62 / 63) always follow their
// routes.
func routingGovernsChannel(channel *Channel) bool {
	return constant.SupportsAdvancedCustomRoutes(channel.Type) ||
		model_setting.GetGlobalSettings().ProtocolRouting.Enabled
}

// ProtocolRoutingActive reports whether the channel's routing explicitly
// decides the governed entries (Chat Completions / Responses / Messages) of a
// channel type with an adaptor, i.e. the channel test must follow it.
func ProtocolRoutingActive(channel *Channel) bool {
	if channel == nil || constant.SupportsAdvancedCustomRoutes(channel.Type) ||
		!model_setting.GetGlobalSettings().ProtocolRouting.Enabled {
		return false
	}
	routing, _ := channel.GetChannelRouting()
	return routing.GovernsUpstreamProtocols()
}

// routingRequestPathSupport classifies a canonical, non-empty request path.
//
//   - reject → unsupported.
//   - proxy → native when the route forwards the body unchanged, else a
//     fallback; on channel types with an adaptor a converting route is
//     unusable with body pass-through.
//   - adapter, explicit route: native when the type adaptor forwards the
//     protocol unchanged; otherwise the adaptor's capability decides, the
//     protocol orders as a fallback when the adaptor converts it, and such a
//     conversion is unusable with body pass-through.
//   - adapter by default: the type capability decides; conversions order as
//     fallback.
//
// With the global switch off, channel types with an adaptor accept every
// path their capability allows, all ordered as native.
func routingRequestPathSupport(channel *Channel, requestPath string, modelName string) RequestPathSupport {
	if !routingGovernsChannel(channel) {
		if !channelTypeSupportsRequestPath(channel, requestPath, modelName) {
			return RequestPathUnsupported
		}
		return RequestPathNative
	}
	adaptorBacked := !constant.SupportsAdvancedCustomRoutes(channel.Type)
	routing, _ := channel.GetChannelRouting()
	target := routing.Target(requestPath, strings.TrimSpace(modelName))
	protocol := constant.RequestPathUpstreamProtocol(requestPath)
	switch target.Mode {
	case dto.ChannelRouteModeProxy:
		if target.Route.SupportsPassThroughBody() {
			return RequestPathNative
		}
		if adaptorBacked && ChannelPassThroughBody(channel) {
			return RequestPathUnsupported
		}
		return RequestPathFallback
	case dto.ChannelRouteModeAdapter:
		if target.Explicit && protocol != "" {
			if native, known := constant.LegacyNativeUpstreamProtocol(channel.Type, protocol); known && native {
				return RequestPathNative
			}
		}
		if !channelTypeSupportsRequestPath(channel, requestPath, modelName) {
			return RequestPathUnsupported
		}
		support := adaptorTier(channel.Type, protocol)
		if support == RequestPathFallback && target.Explicit && ChannelPassThroughBody(channel) {
			return RequestPathUnsupported
		}
		return support
	default:
		return RequestPathUnsupported
	}
}

// adaptorTier orders a path the type adaptor serves: protocols it forwards
// unchanged are native, the ones it converts are fallbacks. Paths outside the
// governed protocols and types without a known table entry are native.
func adaptorTier(channelType int, protocol string) RequestPathSupport {
	if protocol == "" {
		return RequestPathNative
	}
	native, known := constant.LegacyNativeUpstreamProtocol(channelType, protocol)
	if !known || native {
		return RequestPathNative
	}
	return RequestPathFallback
}

// channelRoutingEndpointTypes lists the endpoint types a channel offers for
// model in the model marketplace: a reject-by-default table offers its routes,
// every other channel its type's endpoints.
func channelRoutingEndpointTypes(channel *Channel, modelName string) ([]constant.EndpointType, bool) {
	if channel == nil || !routingGovernsChannel(channel) {
		return nil, false
	}
	routing, _ := channel.GetChannelRouting()
	if routing.EffectiveDefault() != dto.ChannelRoutingDefaultReject {
		return nil, false
	}
	return routing.RouteEndpointTypesForModel(modelName), true
}
