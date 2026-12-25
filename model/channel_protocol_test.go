package model

import (
	"testing"

	"eflow.local/new-api/common"
	"eflow.local/new-api/constant"
	"eflow.local/new-api/dto"
	"eflow.local/new-api/internal/routingfixture"
	"eflow.local/new-api/internal/testconfig"
	"eflow.local/new-api/setting/model_setting"
	"github.com/stretchr/testify/require"
)

// protocolTestChannel stores the routing table of a channel described by its
// native protocols (routingfixture.ProtocolTable).
func protocolTestChannel(t *testing.T, id int, channelType int, priority int64, protocols []string, passThrough bool) *Channel {
	t.Helper()
	settings, err := common.Marshal(dto.ChannelOtherSettings{ChannelRouting: routingfixture.ProtocolTable(channelType, protocols, nil)})
	require.NoError(t, err)
	setting, err := common.Marshal(dto.ChannelSettings{PassThroughBodyEnabled: passThrough})
	require.NoError(t, err)
	return &Channel{
		Id:            id,
		Type:          channelType,
		Priority:      common.GetPointer(priority),
		OtherSettings: string(settings),
		Setting:       common.GetPointer(string(setting)),
	}
}

func TestChannelRequestPathSupportDeclaredProtocols(t *testing.T) {
	channel := protocolTestChannel(t, 1, constant.ChannelTypeOpenAI, 0, []string{"messages", "chat"}, false)

	require.Equal(t, RequestPathNative, ChannelRequestPathSupport(channel, "/v1/messages", "m"))
	require.Equal(t, RequestPathNative, ChannelRequestPathSupport(channel, "/v1/chat/completions", "m"))
	// responses is not confirmed: the channel serves it only through Chat.
	require.Equal(t, RequestPathFallback, ChannelRequestPathSupport(channel, "/v1/responses", "m"))
}

func TestChannelRequestPathSupportWithoutChatUsesAdaptorConversion(t *testing.T) {
	// A Messages-only Anthropic upstream (e.g. cx2cc) still serves Chat through
	// the Claude adaptor's own conversion; that adaptor never served Responses.
	channel := protocolTestChannel(t, 1, constant.ChannelTypeAnthropic, 0, []string{"messages"}, false)
	require.Equal(t, RequestPathNative, ChannelRequestPathSupport(channel, "/v1/messages", "m"))
	require.Equal(t, RequestPathFallback, ChannelRequestPathSupport(channel, "/v1/chat/completions", "m"))
	require.Equal(t, RequestPathUnsupported, ChannelRequestPathSupport(channel, "/v1/responses", "m"))

	passThrough := protocolTestChannel(t, 1, constant.ChannelTypeAnthropic, 0, []string{"messages"}, true)
	require.Equal(t, RequestPathUnsupported, ChannelRequestPathSupport(passThrough, "/v1/chat/completions", "m"))

	// The OpenAI adaptor converts into Chat, which this channel did not confirm.
	responsesOnly := protocolTestChannel(t, 1, constant.ChannelTypeOpenAI, 0, []string{"responses"}, false)
	require.Equal(t, RequestPathUnsupported, ChannelRequestPathSupport(responsesOnly, "/v1/messages", "m"))
}

func TestChannelRequestPathSupportPassThroughHasNoFallback(t *testing.T) {
	channel := protocolTestChannel(t, 1, constant.ChannelTypeAnthropic, 0, []string{"messages", "chat"}, true)

	require.Equal(t, RequestPathNative, ChannelRequestPathSupport(channel, "/v1/messages", "m"))
	require.Equal(t, RequestPathUnsupported, ChannelRequestPathSupport(channel, "/v1/responses", "m"))
}

func TestChannelRequestPathSupportLegacyOrdering(t *testing.T) {
	openai := protocolTestChannel(t, 1, constant.ChannelTypeOpenAI, 0, nil, false)
	anthropic := protocolTestChannel(t, 2, constant.ChannelTypeAnthropic, 0, nil, false)

	// Undeclared channels keep their accepted paths; conversions order as fallback.
	require.Equal(t, RequestPathFallback, ChannelRequestPathSupport(openai, "/v1/messages", "m"))
	require.Equal(t, RequestPathNative, ChannelRequestPathSupport(openai, "/v1/responses", "m"))
	require.Equal(t, RequestPathNative, ChannelRequestPathSupport(anthropic, "/v1/messages", "m"))
	require.Equal(t, RequestPathFallback, ChannelRequestPathSupport(anthropic, "/v1/chat/completions", "m"))
	require.Equal(t, RequestPathUnsupported, ChannelRequestPathSupport(anthropic, "/v1/responses", "m"))
}

func TestChannelRequestPathSupportOutOfScopeTypeIgnoresDeclaration(t *testing.T) {
	channel := protocolTestChannel(t, 1, constant.ChannelTypeCodex, 0, []string{"chat"}, false)
	require.Equal(t, RequestPathNative, ChannelRequestPathSupport(channel, "/v1/responses", "m"))
}

func TestChannelRequestPathSupportSwitchOffRestoresLegacy(t *testing.T) {
	routing := model_setting.DefaultProtocolRoutingSettings()
	routing.Enabled = false
	testconfig.Set(t, "global", map[string]string{"protocol_routing": testconfig.JSON(t, routing)})

	declared := protocolTestChannel(t, 1, constant.ChannelTypeAnthropic, 0, []string{"messages"}, false)
	// Legacy Anthropic accepts Chat by converting it, even though chat is not declared.
	require.Equal(t, RequestPathNative, ChannelRequestPathSupport(declared, "/v1/chat/completions", "m"))
	require.Equal(t, RequestPathNative, orderingSupport(declared, "/v1/chat/completions", "m"))
}

func protocolStateChannel(t *testing.T, channelType int, native []string, rejected []string, passThrough bool) *Channel {
	t.Helper()
	other, err := common.Marshal(dto.ChannelOtherSettings{ChannelRouting: routingfixture.ProtocolTable(channelType, native, rejected)})
	require.NoError(t, err)
	setting, err := common.Marshal(dto.ChannelSettings{PassThroughBodyEnabled: passThrough})
	require.NoError(t, err)
	return &Channel{Id: 1, Type: channelType, OtherSettings: string(other), Setting: common.GetPointer(string(setting))}
}

func TestChannelRequestPathSupportRejectedProtocols(t *testing.T) {
	// OpenAI: messages native, chat native, responses rejected instead of Chat fallback.
	openai := protocolStateChannel(t, constant.ChannelTypeOpenAI, []string{"messages", "chat"}, []string{"responses"}, false)
	require.Equal(t, RequestPathNative, ChannelRequestPathSupport(openai, "/v1/messages", "m"))
	require.Equal(t, RequestPathNative, ChannelRequestPathSupport(openai, "/v1/chat/completions", "m"))
	require.Equal(t, RequestPathUnsupported, ChannelRequestPathSupport(openai, "/v1/responses", "m"))
	require.False(t, ChannelSupportsRequestPath(openai, "/pg/responses?x=1", "m"))

	// Fallback still works for a protocol left in neither list.
	fallback := protocolStateChannel(t, constant.ChannelTypeOpenAI, []string{"chat"}, []string{"messages"}, false)
	require.Equal(t, RequestPathUnsupported, ChannelRequestPathSupport(fallback, "/v1/messages", "m"))
	require.Equal(t, RequestPathFallback, ChannelRequestPathSupport(fallback, "/v1/responses", "m"))

	// Anthropic: rejecting chat removes the adaptor conversion; leaving it keeps it.
	anthropic := protocolStateChannel(t, constant.ChannelTypeAnthropic, []string{"messages"}, []string{"chat"}, false)
	require.Equal(t, RequestPathNative, ChannelRequestPathSupport(anthropic, "/v1/messages", "m"))
	require.Equal(t, RequestPathUnsupported, ChannelRequestPathSupport(anthropic, "/v1/chat/completions", "m"))
	adaptor := protocolStateChannel(t, constant.ChannelTypeAnthropic, []string{"messages"}, []string{"responses"}, false)
	require.Equal(t, RequestPathFallback, ChannelRequestPathSupport(adaptor, "/v1/chat/completions", "m"))

	// A native protocol wins over a conflicting rejection.
	conflict := protocolStateChannel(t, constant.ChannelTypeOpenAI, []string{"chat"}, []string{"chat"}, false)
	require.Equal(t, RequestPathNative, ChannelRequestPathSupport(conflict, "/v1/chat/completions", "m"))
}

func TestChannelRequestPathSupportEmptyTableFollowsTypeDefaults(t *testing.T) {
	// A table without routes (and the adapter default) governs nothing: the
	// type defaults decide, as for a channel without a stored table.
	channel := protocolStateChannel(t, constant.ChannelTypeOpenAI, nil, []string{"messages", "chat", "responses"}, false)
	require.False(t, ProtocolRoutingActive(channel))
	require.Equal(t, RequestPathFallback, ChannelRequestPathSupport(channel, "/v1/messages", "m"))
	require.Equal(t, RequestPathNative, ChannelRequestPathSupport(channel, "/v1/chat/completions", "m"))
}

func TestChannelRequestPathSupportProtocolStatesGovernOnlyTheirPaths(t *testing.T) {
	// Routing-active: the routes decide the three governed paths; every other
	// endpoint follows the type capability.
	active := protocolStateChannel(t, constant.ChannelTypeOpenAI, []string{"messages", "chat"}, []string{"responses"}, false)
	require.Equal(t, RequestPathNative, ChannelRequestPathSupport(active, "/v1/messages", "m"))
	require.Equal(t, RequestPathNative, ChannelRequestPathSupport(active, "/v1/chat/completions", "m"))
	require.Equal(t, RequestPathUnsupported, ChannelRequestPathSupport(active, "/v1/responses", "m"))
	require.Equal(t, RequestPathNative, ChannelRequestPathSupport(active, "/v1/embeddings", "m"))
	require.Equal(t, RequestPathNative, ChannelRequestPathSupport(active, "/v1/images/generations", "m"))

	// Not routing-active (no routes): the type capability decides every path.
	undeclared := protocolStateChannel(t, constant.ChannelTypeAnthropic, nil, nil, false)
	require.True(t, ChannelSupportsRequestPath(undeclared, "/v1/messages", "m"))
	require.True(t, ChannelSupportsRequestPath(undeclared, "/v1/chat/completions", "m"))
	require.False(t, ChannelSupportsRequestPath(undeclared, "/v1/responses", "m"))
}

func TestChannelRequestPathSupportSwitchOffIgnoresProtocolStates(t *testing.T) {
	routing := model_setting.DefaultProtocolRoutingSettings()
	routing.Enabled = false
	testconfig.Set(t, "global", map[string]string{"protocol_routing": testconfig.JSON(t, routing)})

	rejected := protocolStateChannel(t, constant.ChannelTypeOpenAI, []string{"chat"}, []string{"messages", "responses"}, false)
	require.Equal(t, RequestPathNative, ChannelRequestPathSupport(rejected, "/v1/messages", "m"))
	require.Equal(t, RequestPathNative, ChannelRequestPathSupport(rejected, "/v1/responses", "m"))
}

// eflow: phase 8 — the retired keys never route. A channel that still carries
// upstream_protocols / rejected_protocols / advanced_custom (of any shape) but
// no stored table follows its type defaults; its settings parse without being
// reset (GetOtherSettings would write "{}" back on a parse failure).
func TestRetiredRoutingKeysAreIgnored(t *testing.T) {
	retired := `{"upstream_protocols":["chat"],"rejected_protocols":["messages","responses"],` +
		`"upstream_protocols_confirmed_at":1700000000,"upstream_protocols_confirmed_by":1,` +
		`"advanced_custom":{"advanced_routes":[{"incoming_path":"/v1/chat/completions","upstream_path":"/x","converter":"none"}]}}`
	malformed := `{"upstream_protocols":"chat","rejected_protocols":{"x":1},"upstream_protocols_confirmed_at":"soon",` +
		`"upstream_protocols_confirmed_by":[1],"advanced_custom":"routes","claude_beta_query":true}`
	for _, raw := range []string{retired, malformed} {
		openai := &Channel{Id: 0, Type: constant.ChannelTypeOpenAI, OtherSettings: raw}
		settings := openai.GetOtherSettings()
		require.Equal(t, raw, openai.OtherSettings, "parsed without resetting settings")
		require.Nil(t, settings.AdvancedCustom)
		routing, stored := openai.GetChannelRouting()
		require.False(t, stored)
		require.Equal(t, dto.ChannelRoutingDefaultAdapter, routing.EffectiveDefault())
		require.Empty(t, routing.Routes)
		require.False(t, ProtocolRoutingActive(openai))
		require.Equal(t, RequestPathFallback, ChannelRequestPathSupport(openai, "/v1/messages", "m"), "rejected_protocols is ignored")
		require.Equal(t, RequestPathNative, ChannelRequestPathSupport(openai, "/v1/responses", "m"))

		custom := &Channel{Id: 0, Type: constant.ChannelTypeCustom, OtherSettings: raw}
		require.Nil(t, ChannelProxyConfig(custom), "advanced_custom is ignored")
		routing, _ = custom.GetChannelRouting()
		require.Equal(t, dto.ChannelRoutingDefaultAdapter, routing.EffectiveDefault())
		require.Empty(t, routing.Routes)

		// Writing settings back through the struct keeps the retired keys.
		encoded, err := common.Marshal(settings)
		require.NoError(t, err)
		for _, key := range []string{"upstream_protocols", "rejected_protocols", "upstream_protocols_confirmed_at", "upstream_protocols_confirmed_by", "advanced_custom"} {
			require.Contains(t, string(encoded), `"`+key+`":`)
		}
		var before, after map[string]any
		require.NoError(t, common.UnmarshalJsonStr(raw, &before))
		require.NoError(t, common.Unmarshal(encoded, &after))
		for key, value := range before {
			require.Equal(t, value, after[key], key)
		}
	}
}

func TestOrderChannelTiersPutsNativeBeforeFallback(t *testing.T) {
	nativeLow := &Channel{Id: 1, Priority: common.GetPointer[int64](2)}
	fallbackHigh := &Channel{Id: 2, Priority: common.GetPointer[int64](5)}
	nativeHigh := &Channel{Id: 3, Priority: common.GetPointer[int64](5)}

	tiers := orderChannelTiers([]supportedChannel{
		{channel: nativeLow, support: RequestPathNative},
		{channel: fallbackHigh, support: RequestPathFallback},
		{channel: nativeHigh, support: RequestPathNative},
	})
	require.Equal(t, [][]*Channel{{nativeHigh}, {nativeLow}, {fallbackHigh}}, tiers)
}

func TestSelectRetryTierSkipsTriedChannels(t *testing.T) {
	a, b, c, d := &Channel{Id: 1}, &Channel{Id: 2}, &Channel{Id: 3}, &Channel{Id: 4}
	tiers := [][]*Channel{{a, b, c}, {d}}

	// Each retry still moves one tier down.
	selected, ok := selectRetryTier(tiers, 1, map[int]struct{}{1: {}})
	require.True(t, ok)
	require.Equal(t, []*Channel{d}, selected)

	// The clamped last tier is used up: untried higher-tier channels are next.
	selected, ok = selectRetryTier(tiers, 2, map[int]struct{}{1: {}, 4: {}})
	require.True(t, ok)
	require.Equal(t, []*Channel{b, c}, selected)

	_, ok = selectRetryTier(tiers, 2, map[int]struct{}{1: {}, 2: {}, 3: {}, 4: {}})
	require.False(t, ok)
}
