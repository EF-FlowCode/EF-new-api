package dto

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"eflow.local/new-api/common"
	"eflow.local/new-api/constant"
)

// eflow: unified channel routing (settings.channel_routing).
//
// One routing table per channel replaces the three earlier mechanisms: the
// confirmed upstream protocols of OpenAI / Anthropic channels
// (upstream_protocols / rejected_protocols), Advanced Custom routes
// (advanced_custom on types 8 / 62 / 63) and the removed endpoint whitelist.
// The channel editor writes the table; a channel without one follows its type
// defaults (DefaultChannelRouting). The retired keys are no longer read
// (phase 8).

const (
	// ChannelRoutingDefaultAdapter hands every unmatched path to the channel
	// type's adaptor (its own capability filter still applies).
	ChannelRoutingDefaultAdapter = "adapter"
	// ChannelRoutingDefaultReject serves only the listed routes.
	ChannelRoutingDefaultReject = "reject"

	// ChannelRouteModeAdapter hands the entry to the channel type's adaptor,
	// keeping its field filtering, beta query and Chat→Responses policy.
	ChannelRouteModeAdapter = "adapter"
	// ChannelRouteModeProxy relays through the route's upstream path and
	// converter (the Advanced Custom adaptor).
	ChannelRouteModeProxy = "proxy"
	// ChannelRouteModeReject never serves the entry.
	ChannelRouteModeReject = "reject"
)

// ChannelRoute is one routing entry: the Advanced Custom route fields (left
// empty for adapter / reject entries) plus the routing mode.
type ChannelRoute struct {
	AdvancedCustomRoute
	Mode string `json:"mode,omitempty"`
	// FallbackToChat retries a failed native attempt once on the same channel
	// through Chat: Messages / Responses entries convert to
	// /v1/chat/completions; the Chat entry itself is retried through the type
	// adaptor. Only fallback-class errors trigger it and never with body
	// pass-through (service.ClassifyProtocolFailure). Effective on channel
	// types with an adaptor (not 8 / 62 / 63).
	FallbackToChat bool `json:"fallback_to_chat,omitempty"`
}

// ChannelRouting is the routing table of a channel.
type ChannelRouting struct {
	// Default applies to paths no route matches: "adapter" (empty) or "reject".
	Default string         `json:"default,omitempty"`
	Routes  []ChannelRoute `json:"routes,omitempty"`
	// Probe, ConfirmedAt and ConfirmedBy are metadata for the editor (preset
	// recommendation, who confirmed the table); they never affect routing.
	Probe       *UpstreamProtocolProbeResult `json:"probe,omitempty"`
	ConfirmedAt int64                        `json:"confirmed_at,omitempty"`
	ConfirmedBy int                          `json:"confirmed_by,omitempty"`

	// invalid keeps a stored value this binary cannot parse. It never governs
	// routing (the type defaults apply instead) and is written back
	// unchanged, so a malformed or newer value cannot wipe the whole settings
	// object (model.Channel.GetOtherSettings resets settings it cannot parse).
	invalid []byte
}

type channelRoutingJSON ChannelRouting

// UnmarshalJSON never fails: an unparsable value is kept as invalid.
func (r *ChannelRouting) UnmarshalJSON(data []byte) error {
	var parsed channelRoutingJSON
	if err := common.Unmarshal(data, &parsed); err != nil {
		*r = ChannelRouting{invalid: append([]byte(nil), data...)}
		return nil
	}
	*r = ChannelRouting(parsed)
	return nil
}

// MarshalJSON writes an unparsable stored value back unchanged.
func (r ChannelRouting) MarshalJSON() ([]byte, error) {
	if r.invalid != nil {
		return r.invalid, nil
	}
	return common.Marshal(channelRoutingJSON(r))
}

// Usable reports whether the stored table can govern routing.
func (r *ChannelRouting) Usable() bool {
	return r != nil && r.invalid == nil
}

// EffectiveDefault normalizes Default; an unknown value serves nothing.
func (r *ChannelRouting) EffectiveDefault() string {
	if r == nil {
		return ChannelRoutingDefaultAdapter
	}
	switch strings.ToLower(strings.TrimSpace(r.Default)) {
	case "", ChannelRoutingDefaultAdapter:
		return ChannelRoutingDefaultAdapter
	default:
		return ChannelRoutingDefaultReject
	}
}

// EffectiveMode normalizes Mode. An empty mode means proxy when the route has
// an upstream path, else adapter; an unknown mode serves nothing.
func (r ChannelRoute) EffectiveMode() string {
	switch mode := strings.ToLower(strings.TrimSpace(r.Mode)); mode {
	case ChannelRouteModeAdapter, ChannelRouteModeProxy, ChannelRouteModeReject:
		return mode
	case "":
		if strings.TrimSpace(r.UpstreamPath) != "" {
			return ChannelRouteModeProxy
		}
		return ChannelRouteModeAdapter
	default:
		return ChannelRouteModeReject
	}
}

// matches reports whether the route serves requestPath for model, with the
// Advanced Custom matching rules (exact path, {model} placeholder,
// generateContent / streamGenerateContent, model list with re: patterns).
func (r ChannelRoute) matches(requestPath string, model string) bool {
	config := AdvancedCustomConfig{Routes: []AdvancedCustomRoute{r.AdvancedCustomRoute}}
	return config.SupportsPathForModel(requestPath, model)
}

// ChannelRouteTarget is what routing decided for one request path and model.
type ChannelRouteTarget struct {
	// Mode is adapter, proxy or reject.
	Mode string
	// Explicit reports that Route matched; otherwise Default applied.
	Explicit bool
	Route    ChannelRoute
}

// Target returns the first route matching requestPath (canonical, see
// CanonicalRelayPath) and model, or the default.
func (r *ChannelRouting) Target(requestPath string, model string) ChannelRouteTarget {
	if r != nil {
		for _, route := range r.Routes {
			if route.matches(requestPath, model) {
				return ChannelRouteTarget{Mode: route.EffectiveMode(), Explicit: true, Route: route}
			}
		}
	}
	return ChannelRouteTarget{Mode: r.EffectiveDefault()}
}

// GovernsUpstreamProtocols reports whether a route explicitly decides one of
// the governed entries (Chat Completions, Responses, Messages). It replaces
// "the channel declares upstream protocols".
func (r *ChannelRouting) GovernsUpstreamProtocols() bool {
	if r == nil {
		return false
	}
	for _, route := range r.Routes {
		if constant.RequestPathUpstreamProtocol(strings.TrimSpace(route.IncomingPath)) != "" {
			return true
		}
	}
	return false
}

// ProxyConfig returns the proxy routes, in order, as the Advanced Custom
// configuration the relay adaptor and management features consume (model
// list and balance routes included); nil without proxy routes.
func (r *ChannelRouting) ProxyConfig() *AdvancedCustomConfig {
	if r == nil {
		return nil
	}
	routes := make([]AdvancedCustomRoute, 0, len(r.Routes))
	for _, route := range r.Routes {
		if route.EffectiveMode() == ChannelRouteModeProxy {
			routes = append(routes, route.AdvancedCustomRoute)
		}
	}
	if len(routes) == 0 {
		return nil
	}
	return &AdvancedCustomConfig{Routes: routes}
}

// RouteEndpointTypesForModel lists the endpoint types the non-reject routes
// serve for model, in route order. It is what a reject-by-default channel
// offers (model marketplace); adapter-by-default channels offer their type's
// endpoints instead.
func (r *ChannelRouting) RouteEndpointTypesForModel(model string) []constant.EndpointType {
	if r == nil {
		return nil
	}
	config := AdvancedCustomConfig{}
	for _, route := range r.Routes {
		if route.EffectiveMode() != ChannelRouteModeReject {
			config.Routes = append(config.Routes, route.AdvancedCustomRoute)
		}
	}
	endpoints := config.SupportedEndpointTypesForModel(model)
	converted := make([]constant.EndpointType, 0, len(endpoints))
	for _, endpoint := range endpoints {
		converted = append(converted, constant.EndpointType(string(endpoint)))
	}
	return converted
}

// ResolveChannelRouting returns the routing that governs a channel: the
// stored channel_routing when present and parsable, else the type defaults
// (DefaultChannelRouting). vLLM / SGLang always use their fixed route preset.
// settings must come from model.Channel.GetOtherSettings (preset applied).
// stored reports which source was used. The result must not be modified.
func ResolveChannelRouting(channelType int, settings *ChannelOtherSettings) (routing *ChannelRouting, stored bool) {
	if settings != nil && settings.ChannelRouting.Usable() &&
		channelType != constant.ChannelTypeVLLM && channelType != constant.ChannelTypeSGLang {
		return settings.ChannelRouting, true
	}
	return DefaultChannelRouting(channelType, settings), false
}

// DefaultChannelRouting is the routing of a channel without a usable stored
// table: no routes and the adapter default (the channel type's adaptor serves
// what it can), except vLLM / SGLang, whose fixed preset (applied to
// settings.AdvancedCustom by model.Channel.GetOtherSettings) becomes proxy
// routes with the reject default.
//
// Since phase 8 the retired keys (upstream_protocols, rejected_protocols,
// advanced_custom) are never read: a channel that only has them follows its
// type defaults. Production confirmed a stored table for every channel that
// declared them before this binary was released.
func DefaultChannelRouting(channelType int, settings *ChannelOtherSettings) *ChannelRouting {
	if channelType == constant.ChannelTypeSub2API {
		return Sub2APIDefaultRouting()
	}
	routing := &ChannelRouting{Default: ChannelRoutingDefaultAdapter}
	if channelType != constant.ChannelTypeVLLM && channelType != constant.ChannelTypeSGLang {
		return routing
	}
	if settings == nil || settings.AdvancedCustom == nil {
		return routing
	}
	if settings.AdvancedCustom.HasRelayRoutes() {
		routing.Default = ChannelRoutingDefaultReject
	}
	for _, route := range settings.AdvancedCustom.Routes {
		routing.Routes = append(routing.Routes, ChannelRoute{AdvancedCustomRoute: route, Mode: ChannelRouteModeProxy})
	}
	return routing
}

// SameRoutes reports whether two tables route identically, ignoring the
// probe and confirmation metadata.
func (r *ChannelRouting) SameRoutes(other *ChannelRouting) bool {
	if !r.Usable() || !other.Usable() {
		return false
	}
	a, errA := common.Marshal(ChannelRouting{Default: r.Default, Routes: r.Routes})
	b, errB := common.Marshal(ChannelRouting{Default: other.Default, Routes: other.Routes})
	return errA == nil && errB == nil && string(a) == string(b)
}

// SetChannelRoutingJSON returns the settings JSON raw with channel_routing
// set to routing; every other key of raw is kept byte for byte, so keys this
// binary does not know (or no longer reads) survive.
func SetChannelRoutingJSON(raw string, routing *ChannelRouting) (string, error) {
	object := map[string]json.RawMessage{}
	if strings.TrimSpace(raw) != "" {
		if err := common.UnmarshalJsonStr(raw, &object); err != nil {
			return "", err
		}
		if object == nil {
			object = map[string]json.RawMessage{}
		}
	}
	encoded, err := common.Marshal(routing)
	if err != nil {
		return "", err
	}
	object["channel_routing"] = encoded
	data, err := common.Marshal(object)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// ProtocolChatFallbackRoute converts a Messages or Responses request to
// /v1/chat/completions with Bearer authentication.
func ProtocolChatFallbackRoute(requestPath string, protocol string) AdvancedCustomRoute {
	converter := AdvancedCustomConverterOpenAIResponsesToOpenAIChatCompletions
	if protocol == constant.UpstreamProtocolMessages {
		converter = AdvancedCustomConverterAnthropicMessagesToOpenAIChatCompletions
	}
	return AdvancedCustomRoute{
		IncomingPath: requestPath,
		UpstreamPath: "/v1/chat/completions",
		Converter:    converter,
		Auth:         protocolRouteAuth(constant.UpstreamProtocolChat),
	}
}

func protocolRouteAuth(protocol string) *AdvancedCustomRouteAuth {
	if protocol == constant.UpstreamProtocolMessages {
		return &AdvancedCustomRouteAuth{Type: AdvancedCustomAuthTypeHeader, Name: "x-api-key", Value: "{api_key}"}
	}
	return &AdvancedCustomRouteAuth{Type: AdvancedCustomAuthTypeHeader, Name: "Authorization", Value: "Bearer {api_key}"}
}

// CanonicalRelayPath strips the query and maps playground paths (/pg/...) to
// their /v1 endpoint, the form routes match against.
func CanonicalRelayPath(requestPath string) string {
	requestPath = strings.TrimSpace(strings.Split(requestPath, "?")[0])
	if strings.HasPrefix(requestPath, "/pg/") {
		requestPath = "/v1" + strings.TrimPrefix(requestPath, "/pg")
	}
	return requestPath
}

// Validate checks a stored routing table for the given channel type.
func (r *ChannelRouting) Validate(channelType int) error {
	if r == nil {
		return nil
	}
	if r.invalid != nil {
		return errors.New("channel_routing is not a valid routing object")
	}
	switch strings.TrimSpace(r.Default) {
	case "", ChannelRoutingDefaultAdapter, ChannelRoutingDefaultReject:
	default:
		return fmt.Errorf("channel_routing.default is invalid: %s", r.Default)
	}
	adaptorBacked := !constant.SupportsAdvancedCustomRoutes(channelType)
	proxy := AdvancedCustomConfig{}
	overlap := AdvancedCustomConfig{}
	for i, route := range r.Routes {
		path := strings.TrimSpace(route.IncomingPath)
		if path == "" || !strings.HasPrefix(path, "/") || strings.Contains(path, "?") {
			return fmt.Errorf("channel_routing.routes[%d].incoming_path must be a path starting with / without query", i)
		}
		switch route.Mode {
		case ChannelRouteModeProxy:
			proxy.Routes = append(proxy.Routes, route.AdvancedCustomRoute)
		case ChannelRouteModeAdapter, ChannelRouteModeReject:
			if strings.TrimSpace(route.UpstreamPath) != "" || strings.TrimSpace(route.Converter) != "" ||
				route.Auth != nil || route.PassThroughBodyEnabled {
				return fmt.Errorf("channel_routing.routes[%d] with mode %s must not set upstream_path, converter, auth or pass_through_body_enabled", i, route.Mode)
			}
			if path == AdvancedCustomModelListPath || path == AdvancedCustomBalancePath {
				return fmt.Errorf("channel_routing.routes[%d] %s must be a proxy route", i, path)
			}
		default:
			return fmt.Errorf("channel_routing.routes[%d].mode is invalid: %q", i, route.Mode)
		}
		if route.FallbackToChat {
			if route.Mode == ChannelRouteModeReject || !adaptorBacked ||
				constant.RequestPathUpstreamProtocol(path) == "" {
				return fmt.Errorf("channel_routing.routes[%d].fallback_to_chat needs a served Chat Completions, Responses or Messages entry on a channel type with an adaptor", i)
			}
		}
		// Model scoping (catch-all last, no overlaps, valid patterns) is checked
		// across every mode with the Advanced Custom rules.
		overlap.Routes = append(overlap.Routes, AdvancedCustomRoute{
			IncomingPath: path,
			UpstreamPath: "/",
			Converter:    AdvancedCustomConverterNone,
			Models:       route.Models,
		})
	}
	if len(overlap.Routes) > 0 {
		if err := overlap.Validate(); err != nil {
			return fmt.Errorf("channel_routing: %w", err)
		}
	}
	if len(proxy.Routes) > 0 {
		if err := proxy.Validate(); err != nil {
			return fmt.Errorf("channel_routing proxy routes: %w", err)
		}
	}
	return nil
}
