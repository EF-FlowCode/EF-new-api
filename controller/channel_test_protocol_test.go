package controller

import (
	"testing"

	"eflow.local/new-api/common"
	"eflow.local/new-api/constant"
	"eflow.local/new-api/dto"
	"eflow.local/new-api/internal/routingfixture"
	"eflow.local/new-api/internal/testconfig"
	"eflow.local/new-api/model"
	"eflow.local/new-api/setting/model_setting"
	"github.com/stretchr/testify/require"
)

// protocolStateTestChannel stores the routing table of a channel described by
// its native and rejected protocols (routingfixture.ProtocolTable).
func protocolStateTestChannel(t *testing.T, channelType int, native []string, rejected []string) *model.Channel {
	t.Helper()
	other, err := common.Marshal(dto.ChannelOtherSettings{ChannelRouting: routingfixture.ProtocolTable(channelType, native, rejected)})
	require.NoError(t, err)
	return &model.Channel{Id: 7, Type: channelType, OtherSettings: string(other)}
}

func TestResolveProtocolTestPathFollowsProtocolStates(t *testing.T) {
	channel := protocolStateTestChannel(t, constant.ChannelTypeOpenAI, []string{"responses"}, []string{"chat", "messages"})

	// The automatic test moves off the rejected Chat path to a native one.
	endpoint, path, err := resolveProtocolTestPath(channel, "m", "", "/v1/chat/completions")
	require.NoError(t, err)
	require.Equal(t, string(constant.EndpointTypeOpenAIResponse), endpoint)
	require.Equal(t, "/v1/responses", path)

	// An explicit test of a rejected entry fails instead of using the adaptor.
	_, _, err = resolveProtocolTestPath(channel, "m", string(constant.EndpointTypeAnthropic), "/v1/messages")
	require.Error(t, err)

	// Served and out-of-scope paths are unchanged.
	endpoint, path, err = resolveProtocolTestPath(channel, "m", string(constant.EndpointTypeOpenAIResponse), "/v1/responses")
	require.NoError(t, err)
	require.Equal(t, "/v1/responses", path)
	require.Equal(t, string(constant.EndpointTypeOpenAIResponse), endpoint)
	_, path, err = resolveProtocolTestPath(channel, "m", string(constant.EndpointTypeEmbeddings), "/v1/embeddings")
	require.NoError(t, err)
	require.Equal(t, "/v1/embeddings", path)
}

func TestResolveProtocolTestPathKeepsFallbackAndLegacy(t *testing.T) {
	// A fallback entry is still tested on its own path (through Chat).
	fallback := protocolStateTestChannel(t, constant.ChannelTypeOpenAI, []string{"chat"}, nil)
	_, path, err := resolveProtocolTestPath(fallback, "m", string(constant.EndpointTypeAnthropic), "/v1/messages")
	require.NoError(t, err)
	require.Equal(t, "/v1/messages", path)

	// Channels without routes (type defaults) keep the plain test.
	for _, settings := range []string{"", `{"upstream_protocols":["responses"],"rejected_protocols":["chat"]}`} {
		legacy := &model.Channel{Id: 8, Type: constant.ChannelTypeOpenAI, OtherSettings: settings}
		endpoint, path, err := resolveProtocolTestPath(legacy, "m", "", "/v1/chat/completions")
		require.NoError(t, err)
		require.Equal(t, "", endpoint)
		require.Equal(t, "/v1/chat/completions", path)
	}
}

func TestResolveProtocolTestPathSwitchOff(t *testing.T) {
	routing := model_setting.DefaultProtocolRoutingSettings()
	routing.Enabled = false
	testconfig.Set(t, "global", map[string]string{"protocol_routing": testconfig.JSON(t, routing)})

	channel := protocolStateTestChannel(t, constant.ChannelTypeOpenAI, []string{"responses"}, []string{"chat"})
	endpoint, path, err := resolveProtocolTestPath(channel, "m", "", "/v1/chat/completions")
	require.NoError(t, err)
	require.Equal(t, "", endpoint)
	require.Equal(t, "/v1/chat/completions", path)
}
