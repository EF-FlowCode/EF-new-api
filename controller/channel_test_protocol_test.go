package controller

import (
	"testing"

	"eflow.local/new-api/common"
	"eflow.local/new-api/constant"
	"eflow.local/new-api/dto"
	"eflow.local/new-api/internal/testconfig"
	"eflow.local/new-api/model"
	"eflow.local/new-api/setting/model_setting"
	"github.com/stretchr/testify/require"
)

func protocolStateTestChannel(t *testing.T, channelType int, settings dto.ChannelOtherSettings) *model.Channel {
	t.Helper()
	other, err := common.Marshal(settings)
	require.NoError(t, err)
	return &model.Channel{Id: 7, Type: channelType, OtherSettings: string(other)}
}

func TestResolveProtocolTestPathFollowsProtocolStates(t *testing.T) {
	channel := protocolStateTestChannel(t, constant.ChannelTypeOpenAI, dto.ChannelOtherSettings{
		UpstreamProtocols: []string{"responses"},
		RejectedProtocols: []string{"chat", "messages"},
	})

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
	fallback := protocolStateTestChannel(t, constant.ChannelTypeOpenAI, dto.ChannelOtherSettings{
		UpstreamProtocols: []string{"chat"},
	})
	_, path, err := resolveProtocolTestPath(fallback, "m", string(constant.EndpointTypeAnthropic), "/v1/messages")
	require.NoError(t, err)
	require.Equal(t, "/v1/messages", path)

	// Undeclared channels keep the legacy test, manual override included.
	legacy := protocolStateTestChannel(t, constant.ChannelTypeOpenAI, dto.ChannelOtherSettings{
		SupportedEndpointTypes: []string{"openai-response"},
	})
	endpoint, path, err := resolveProtocolTestPath(legacy, "m", "", "/v1/chat/completions")
	require.NoError(t, err)
	require.Equal(t, "", endpoint)
	require.Equal(t, "/v1/chat/completions", path)
}

func TestResolveProtocolTestPathSwitchOff(t *testing.T) {
	routing := model_setting.DefaultProtocolRoutingSettings()
	routing.Enabled = false
	testconfig.Set(t, "global", map[string]string{"protocol_routing": testconfig.JSON(t, routing)})

	channel := protocolStateTestChannel(t, constant.ChannelTypeOpenAI, dto.ChannelOtherSettings{
		UpstreamProtocols: []string{"responses"},
		RejectedProtocols: []string{"chat"},
	})
	endpoint, path, err := resolveProtocolTestPath(channel, "m", "", "/v1/chat/completions")
	require.NoError(t, err)
	require.Equal(t, "", endpoint)
	require.Equal(t, "/v1/chat/completions", path)
}
