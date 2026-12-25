package dto

import (
	"eflow.local/new-api/constant"
	"errors"
	"strings"
)

const (
	SubChat      = "/v1/chat/completions"
	SubMessages  = "/v1/messages"
	SubResponses = "/v1/responses"
	SubCompact   = "/v1/responses/compact"
	SubGemini    = "/v1beta/models/{model}:generateContent"
)

func Sub2APIRoute(path string) ChannelRoute {
	return ChannelRoute{Mode: ChannelRouteModeProxy, AdvancedCustomRoute: AdvancedCustomRoute{
		IncomingPath: path, UpstreamPath: path, Converter: AdvancedCustomConverterNone,
	}}
}

func Sub2APIDefaultRouting() *ChannelRouting {
	return &ChannelRouting{Default: ChannelRoutingDefaultReject, Routes: []ChannelRoute{
		Sub2APIRoute(SubChat), Sub2APIRoute(SubResponses), Sub2APIRoute(SubMessages), Sub2APIRoute(AdvancedCustomModelListPath),
	}}
}

// Only standard relative paths with channel-key authentication are accepted.
// Reject unsupported conversions even if they are valid for a custom channel.
func ValidateSub2API(r *ChannelRouting) error {
	if !r.Usable() || r.Default != ChannelRoutingDefaultReject {
		return errors.New("channel_routing.default")
	}
	if err := r.Validate(constant.ChannelTypeSub2API); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, route := range r.Routes {
		path := route.IncomingPath
		if seen[path] || len(route.Models) > 0 || route.Mode != ChannelRouteModeProxy || route.FallbackToChat {
			return errors.New("channel_routing.routes")
		}
		seen[path] = true
		if a := route.Auth; a != nil {
			if a.Type != "header" || !(strings.EqualFold(a.Name, "Authorization") && a.Value == "Bearer {api_key}" || route.UpstreamPath == SubMessages && strings.EqualFold(a.Name, "x-api-key") && a.Value == "{api_key}" || route.UpstreamPath == SubGemini && strings.EqualFold(a.Name, "x-goog-api-key") && a.Value == "{api_key}") {
				return errors.New("auth")
			}
		}
		switch path {
		case SubChat, SubResponses, SubMessages, SubGemini, SubCompact, AdvancedCustomModelListPath:
		default:
			return errors.New("incoming_path")
		}
		if path == route.UpstreamPath && (route.Converter == "" || route.Converter == "none") {
			continue
		}
		if route.PassThroughBodyEnabled {
			return errors.New("pass_through_body_enabled")
		}
		allowed := map[[2]string]string{
			{SubMessages, SubChat}:      AdvancedCustomConverterAnthropicMessagesToOpenAIChatCompletions,
			{SubResponses, SubChat}:     AdvancedCustomConverterOpenAIResponsesToOpenAIChatCompletions,
			{SubChat, SubResponses}:     AdvancedCustomConverterOpenAIChatCompletionsToOpenAIResponses,
			{SubChat, SubMessages}:      AdvancedCustomConverterOpenAIChatCompletionsToAnthropicMessages,
			{SubResponses, SubMessages}: AdvancedCustomConverterOpenAIResponsesToAnthropicMessages,
		}
		if expected := allowed[[2]string{path, route.UpstreamPath}]; expected == "" || expected != route.Converter {
			return errors.New("upstream_path / converter")
		}
	}
	if !seen[AdvancedCustomModelListPath] || len(seen) < 2 {
		return errors.New("missing model list or relay route")
	}
	return nil
}
