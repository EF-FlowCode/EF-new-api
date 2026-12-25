package dto

import (
	"testing"

	"eflow.local/new-api/common"
	"eflow.local/new-api/constant"
	"github.com/stretchr/testify/require"
)

func TestChannelRoutingJSONShape(t *testing.T) {
	routing := ChannelRouting{
		Default: ChannelRoutingDefaultAdapter,
		Routes: []ChannelRoute{
			{AdvancedCustomRoute: AdvancedCustomRoute{IncomingPath: "/v1/chat/completions"}, Mode: ChannelRouteModeAdapter, FallbackToChat: true},
			{AdvancedCustomRoute: AdvancedCustomRoute{
				IncomingPath: "/v1/messages", UpstreamPath: "/v1/messages", Converter: AdvancedCustomConverterNone,
				Auth: &AdvancedCustomRouteAuth{Type: AdvancedCustomAuthTypeHeader, Name: "x-api-key", Value: "{api_key}"},
			}, Mode: ChannelRouteModeProxy, FallbackToChat: true},
			{AdvancedCustomRoute: AdvancedCustomRoute{IncomingPath: "/v1/responses"}, Mode: ChannelRouteModeReject},
		},
		ConfirmedAt: 1765000000,
		ConfirmedBy: 1,
	}
	encoded, err := common.Marshal(routing)
	require.NoError(t, err)
	require.JSONEq(t, `{
		"default":"adapter",
		"routes":[
			{"incoming_path":"/v1/chat/completions","mode":"adapter","fallback_to_chat":true},
			{"incoming_path":"/v1/messages","upstream_path":"/v1/messages","converter":"none",
			 "auth":{"type":"header","name":"x-api-key","value":"{api_key}"},"mode":"proxy","fallback_to_chat":true},
			{"incoming_path":"/v1/responses","mode":"reject"}
		],
		"confirmed_at":1765000000,
		"confirmed_by":1
	}`, string(encoded))

	var decoded ChannelRouting
	require.NoError(t, common.Unmarshal(encoded, &decoded))
	require.Equal(t, routing, decoded)
	require.NoError(t, decoded.Validate(constant.ChannelTypeOpenAI))
}

func TestChannelRoutingUnparsableValueIsKeptAndIgnored(t *testing.T) {
	var settings ChannelOtherSettings
	require.NoError(t, common.UnmarshalJsonStr(`{"claude_beta_query":true,"channel_routing":{"default":["x"]}}`, &settings))
	require.True(t, settings.ClaudeBetaQuery)
	require.NotNil(t, settings.ChannelRouting)
	require.False(t, settings.ChannelRouting.Usable())
	require.Error(t, settings.ChannelRouting.Validate(constant.ChannelTypeOpenAI))
	routing, stored := ResolveChannelRouting(constant.ChannelTypeOpenAI, &settings)
	require.False(t, stored)
	require.Equal(t, ChannelRoutingDefaultAdapter, routing.Default)

	encoded, err := common.Marshal(settings)
	require.NoError(t, err)
	require.JSONEq(t, `{"claude_beta_query":true,"channel_routing":{"default":["x"]}}`, string(encoded))
}

func TestChannelRoutingModesAndTarget(t *testing.T) {
	require.Equal(t, ChannelRouteModeProxy, ChannelRoute{AdvancedCustomRoute: AdvancedCustomRoute{UpstreamPath: "/x"}}.EffectiveMode())
	require.Equal(t, ChannelRouteModeAdapter, ChannelRoute{}.EffectiveMode())
	require.Equal(t, ChannelRouteModeReject, ChannelRoute{Mode: "future-mode"}.EffectiveMode())
	require.Equal(t, ChannelRoutingDefaultReject, (&ChannelRouting{Default: "future"}).EffectiveDefault())
	require.Equal(t, ChannelRoutingDefaultAdapter, (*ChannelRouting)(nil).EffectiveDefault())

	routing := &ChannelRouting{
		Default: ChannelRoutingDefaultReject,
		Routes: []ChannelRoute{
			{AdvancedCustomRoute: AdvancedCustomRoute{IncomingPath: "/v1/chat/completions", Models: []string{"re:^gpt-"}}, Mode: ChannelRouteModeAdapter},
			{AdvancedCustomRoute: AdvancedCustomRoute{IncomingPath: "/v1/chat/completions", UpstreamPath: "/chat"}, Mode: ChannelRouteModeProxy},
			{AdvancedCustomRoute: AdvancedCustomRoute{IncomingPath: "/v1beta/models/{model}:generateContent", UpstreamPath: "/gemini"}, Mode: ChannelRouteModeProxy},
		},
	}
	require.Equal(t, ChannelRouteModeAdapter, routing.Target("/v1/chat/completions", "gpt-5").Mode)
	target := routing.Target("/v1/chat/completions", "other")
	require.True(t, target.Explicit)
	require.Equal(t, "/chat", target.Route.UpstreamPath)
	require.Equal(t, ChannelRouteModeProxy, routing.Target("/v1beta/models/g:streamGenerateContent", "g").Mode)
	missing := routing.Target("/v1/embeddings", "m")
	require.False(t, missing.Explicit)
	require.Equal(t, ChannelRouteModeReject, missing.Mode)
	require.True(t, routing.GovernsUpstreamProtocols())
	require.Len(t, routing.ProxyConfig().Routes, 2)
	require.Equal(t, []constant.EndpointType{constant.EndpointTypeOpenAI, constant.EndpointTypeGemini}, routing.RouteEndpointTypesForModel("gpt-5"))
	require.Equal(t, "/v1/chat/completions", CanonicalRelayPath(" /pg/chat/completions?x=1"))
}

func TestChannelRoutingValidate(t *testing.T) {
	valid := &ChannelRouting{
		Default: ChannelRoutingDefaultReject,
		Routes: []ChannelRoute{
			{AdvancedCustomRoute: AdvancedCustomRoute{IncomingPath: "/v1/messages"}, Mode: ChannelRouteModeAdapter, FallbackToChat: true},
			{AdvancedCustomRoute: ProtocolChatFallbackRoute("/v1/responses", constant.UpstreamProtocolResponses), Mode: ChannelRouteModeProxy},
			{AdvancedCustomRoute: AdvancedCustomRoute{IncomingPath: "/v1/chat/completions", Models: []string{"blocked"}}, Mode: ChannelRouteModeReject},
			{AdvancedCustomRoute: AdvancedCustomRoute{IncomingPath: "/v1/chat/completions"}, Mode: ChannelRouteModeAdapter},
		},
	}
	require.NoError(t, valid.Validate(constant.ChannelTypeAnthropic))
	require.NoError(t, (*ChannelRouting)(nil).Validate(constant.ChannelTypeOpenAI))

	cases := map[string]*ChannelRouting{
		"bad default":            {Default: "sometimes"},
		"no path":                {Routes: []ChannelRoute{{Mode: ChannelRouteModeAdapter}}},
		"query":                  {Routes: []ChannelRoute{{AdvancedCustomRoute: AdvancedCustomRoute{IncomingPath: "/v1/messages?beta=true"}, Mode: ChannelRouteModeAdapter}}},
		"missing mode":           {Routes: []ChannelRoute{{AdvancedCustomRoute: AdvancedCustomRoute{IncomingPath: "/v1/messages"}}}},
		"adapter with upstream":  {Routes: []ChannelRoute{{AdvancedCustomRoute: AdvancedCustomRoute{IncomingPath: "/v1/messages", UpstreamPath: "/x"}, Mode: ChannelRouteModeAdapter}}},
		"reject with fallback":   {Routes: []ChannelRoute{{AdvancedCustomRoute: AdvancedCustomRoute{IncomingPath: "/v1/messages"}, Mode: ChannelRouteModeReject, FallbackToChat: true}}},
		"fallback off-entry":     {Routes: []ChannelRoute{{AdvancedCustomRoute: AdvancedCustomRoute{IncomingPath: "/v1/embeddings"}, Mode: ChannelRouteModeAdapter, FallbackToChat: true}}},
		"proxy without upstream": {Routes: []ChannelRoute{{AdvancedCustomRoute: AdvancedCustomRoute{IncomingPath: "/v1/messages"}, Mode: ChannelRouteModeProxy}}},
		"bad converter":          {Routes: []ChannelRoute{{AdvancedCustomRoute: AdvancedCustomRoute{IncomingPath: "/v1/messages", UpstreamPath: "/x", Converter: "nope"}, Mode: ChannelRouteModeProxy}}},
		"catch-all before scoped": {Routes: []ChannelRoute{
			{AdvancedCustomRoute: AdvancedCustomRoute{IncomingPath: "/v1/messages"}, Mode: ChannelRouteModeReject},
			{AdvancedCustomRoute: AdvancedCustomRoute{IncomingPath: "/v1/messages", Models: []string{"a"}}, Mode: ChannelRouteModeAdapter},
		}},
		"management adapter": {Routes: []ChannelRoute{{AdvancedCustomRoute: AdvancedCustomRoute{IncomingPath: AdvancedCustomModelListPath}, Mode: ChannelRouteModeAdapter}}},
	}
	for name, routing := range cases {
		require.Error(t, routing.Validate(constant.ChannelTypeOpenAI), name)
	}
	// fallback_to_chat needs a channel type with an adaptor.
	require.Error(t, (&ChannelRouting{Routes: []ChannelRoute{{
		AdvancedCustomRoute: AdvancedCustomRoute{IncomingPath: "/v1/messages", UpstreamPath: "/v1/messages"},
		Mode:                ChannelRouteModeProxy, FallbackToChat: true,
	}}}).Validate(constant.ChannelTypeCustom))
}

// eflow: phase 8 — without a stored table a channel gets its type defaults;
// the retired keys never become routes.
func TestDefaultChannelRoutingIgnoresRetiredKeys(t *testing.T) {
	raw := `{"upstream_protocols":["chat"],"rejected_protocols":["messages"],"upstream_protocols_confirmed_at":1,` +
		`"upstream_protocols_confirmed_by":2,"advanced_custom":{"advanced_routes":[{"incoming_path":"/v1/chat/completions","upstream_path":"/c","converter":"none"}]}}`
	var settings ChannelOtherSettings
	require.NoError(t, common.UnmarshalJsonStr(raw, &settings))
	require.Nil(t, settings.AdvancedCustom, "advanced_custom is not read into the runtime field")
	for _, channelType := range []int{constant.ChannelTypeOpenAI, constant.ChannelTypeAnthropic, constant.ChannelTypeCustom, constant.ChannelTypeGemini} {
		routing, stored := ResolveChannelRouting(channelType, &settings)
		require.False(t, stored)
		require.Equal(t, &ChannelRouting{Default: ChannelRoutingDefaultAdapter}, routing, channelType)
		require.False(t, routing.GovernsUpstreamProtocols())
		require.Nil(t, routing.ProxyConfig())
	}

	// vLLM / SGLang keep their preset (applied to the runtime field).
	preset := &AdvancedCustomConfig{Routes: []AdvancedCustomRoute{
		{IncomingPath: "/v1/chat/completions", UpstreamPath: "/v1/chat/completions", Converter: AdvancedCustomConverterNone},
		{IncomingPath: AdvancedCustomModelListPath, UpstreamPath: "/v1/models", Converter: AdvancedCustomConverterNone},
	}}
	settings.AdvancedCustom = preset
	settings.ChannelRouting = &ChannelRouting{Default: ChannelRoutingDefaultAdapter}
	routing, stored := ResolveChannelRouting(constant.ChannelTypeVLLM, &settings)
	require.False(t, stored, "a stored table never overrides the preset")
	require.Equal(t, ChannelRoutingDefaultReject, routing.EffectiveDefault())
	require.Equal(t, preset, routing.ProxyConfig())

	// A stored table wins on every other type.
	routing, stored = ResolveChannelRouting(constant.ChannelTypeCustom, &settings)
	require.True(t, stored)
	require.Same(t, settings.ChannelRouting, routing)

	// Re-encoding keeps the retired keys as they were.
	encoded, err := common.Marshal(ChannelOtherSettings{
		RetiredUpstreamProtocols: settings.RetiredUpstreamProtocols, RetiredRejectedProtocols: settings.RetiredRejectedProtocols,
		RetiredUpstreamProtocolsConfirmedAt: settings.RetiredUpstreamProtocolsConfirmedAt, RetiredUpstreamProtocolsConfirmedBy: settings.RetiredUpstreamProtocolsConfirmedBy,
		RetiredAdvancedCustom: settings.RetiredAdvancedCustom, AdvancedCustom: preset,
	})
	require.NoError(t, err)
	require.JSONEq(t, raw, string(encoded), "the runtime preset is never stored")
}

func TestSetChannelRoutingJSONKeepsOtherKeys(t *testing.T) {
	raw := `{"zeta":{"a":[1,2]},"advanced_custom":"opaque","claude_beta_query":true}`
	routing := &ChannelRouting{Default: ChannelRoutingDefaultReject, Routes: []ChannelRoute{
		{AdvancedCustomRoute: AdvancedCustomRoute{IncomingPath: "/v1/chat/completions"}, Mode: ChannelRouteModeAdapter},
	}}
	next, err := SetChannelRoutingJSON(raw, routing)
	require.NoError(t, err)
	require.JSONEq(t, `{"zeta":{"a":[1,2]},"advanced_custom":"opaque","claude_beta_query":true,
		"channel_routing":{"default":"reject","routes":[{"incoming_path":"/v1/chat/completions","mode":"adapter"}]}}`, next)

	next, err = SetChannelRoutingJSON("", routing)
	require.NoError(t, err)
	require.JSONEq(t, `{"channel_routing":{"default":"reject","routes":[{"incoming_path":"/v1/chat/completions","mode":"adapter"}]}}`, next)

	_, err = SetChannelRoutingJSON("[1]", routing)
	require.Error(t, err)

	stamped := *routing
	stamped.ConfirmedAt, stamped.ConfirmedBy = 5, 6
	require.True(t, routing.SameRoutes(&stamped), "metadata does not count")
	stamped.Default = ""
	require.False(t, routing.SameRoutes(&stamped))
}
