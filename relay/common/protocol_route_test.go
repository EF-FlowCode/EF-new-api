package common

import (
	"encoding/json"
	"net/http/httptest"
	"testing"

	"eflow.local/new-api/common"
	"eflow.local/new-api/constant"
	"eflow.local/new-api/dto"
	"eflow.local/new-api/internal/routingfixture"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func protocolRouteInfo(t *testing.T, path string, channelType int, protocols []string, passThrough bool, fallback bool) (*RelayInfo, *ChannelMeta) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	common.SetContextKey(c, constant.ContextKeyProtocolFallback, fallback)
	info := &RelayInfo{RequestURLPath: path}
	meta := &ChannelMeta{
		ChannelType:          channelType,
		ChannelSetting:       dto.ChannelSettings{PassThroughBodyEnabled: passThrough},
		ChannelOtherSettings: dto.ChannelOtherSettings{ChannelRouting: routingfixture.ProtocolTable(channelType, protocols, nil)},
	}
	info.applyChannelRouting(c, meta)
	info.ChannelMeta = meta
	return info, meta
}

func TestApplyChannelRoutingNativeUsesProxyRouteWhenAdaptorConverts(t *testing.T) {
	info, meta := protocolRouteInfo(t, "/v1/messages", constant.ChannelTypeOpenAI, []string{"messages", "chat"}, false, false)

	require.Equal(t, ProtocolAttemptNative, info.ProtocolAttemptMode)
	require.True(t, info.UsesRouteProxy())
	require.True(t, info.RouteFallbackToChat)
	route := meta.ChannelOtherSettings.AdvancedCustom.Routes[0]
	require.Equal(t, "/v1/messages", route.UpstreamPath)
	require.Equal(t, dto.AdvancedCustomConverterNone, route.Converter)
	require.Equal(t, "x-api-key", route.Auth.Name)
}

func TestApplyChannelRoutingNativeKeepsAdaptorWhenAlreadyNative(t *testing.T) {
	info, meta := protocolRouteInfo(t, "/v1/responses", constant.ChannelTypeOpenAI, []string{"responses"}, false, false)

	require.Equal(t, ProtocolAttemptNative, info.ProtocolAttemptMode)
	require.False(t, info.UsesRouteProxy())
	// Chat is not native: a failed native attempt has nothing to fall back to.
	require.False(t, info.RouteFallbackToChat)
	require.Nil(t, meta.ChannelOtherSettings.AdvancedCustom)
}

func TestApplyChannelRoutingChatFallback(t *testing.T) {
	// responses is not confirmed: Chat fallback even on the first attempt.
	info, meta := protocolRouteInfo(t, "/v1/responses", constant.ChannelTypeAnthropic, []string{"messages", "chat"}, false, false)
	require.Equal(t, ProtocolAttemptChatFallback, info.ProtocolAttemptMode)
	require.False(t, info.RouteFallbackToChat)
	route := meta.ChannelOtherSettings.AdvancedCustom.Routes[0]
	require.Equal(t, "/v1/chat/completions", route.UpstreamPath)
	require.Equal(t, dto.AdvancedCustomConverterOpenAIResponsesToOpenAIChatCompletions, route.Converter)
	require.Equal(t, "Authorization", route.Auth.Name)

	// A requested fallback after a native failure converts Messages to Chat.
	info, meta = protocolRouteInfo(t, "/v1/messages", constant.ChannelTypeAnthropic, []string{"messages", "chat"}, false, true)
	require.Equal(t, ProtocolAttemptChatFallback, info.ProtocolAttemptMode)
	require.Equal(t, dto.AdvancedCustomConverterAnthropicMessagesToOpenAIChatCompletions, meta.ChannelOtherSettings.AdvancedCustom.Routes[0].Converter)

	// The Chat entry falls back to the type adaptor itself.
	info, meta = protocolRouteInfo(t, "/v1/chat/completions", constant.ChannelTypeOpenAI, []string{"chat"}, false, true)
	require.Empty(t, info.ProtocolAttemptMode)
	require.False(t, info.UsesRouteProxy())
	require.Nil(t, meta.ChannelOtherSettings.AdvancedCustom)
}

func TestApplyChannelRoutingNoFallbackWithoutChatOrWithPassThrough(t *testing.T) {
	info, _ := protocolRouteInfo(t, "/v1/messages", constant.ChannelTypeAnthropic, []string{"messages"}, false, true)
	require.Empty(t, info.ProtocolAttemptMode)

	info, _ = protocolRouteInfo(t, "/v1/responses", constant.ChannelTypeAnthropic, []string{"messages", "chat"}, true, false)
	require.Empty(t, info.ProtocolAttemptMode)
	require.False(t, info.UsesRouteProxy())
}

func TestApplyChannelRoutingAdaptorFallbackWithoutChat(t *testing.T) {
	info, meta := protocolRouteInfo(t, "/v1/chat/completions", constant.ChannelTypeAnthropic, []string{"messages"}, false, false)
	require.Equal(t, ProtocolAttemptAdaptorFallback, info.ProtocolAttemptMode)
	require.False(t, info.UsesRouteProxy())
	require.Nil(t, meta.ChannelOtherSettings.AdvancedCustom)

	info, _ = protocolRouteInfo(t, "/v1/chat/completions", constant.ChannelTypeAnthropic, []string{"messages"}, true, false)
	require.Empty(t, info.ProtocolAttemptMode)

	info, _ = protocolRouteInfo(t, "/v1/messages", constant.ChannelTypeOpenAI, []string{"responses"}, false, false)
	require.Empty(t, info.ProtocolAttemptMode)
}

func TestApplyChannelRoutingIgnoresUndeclaredAndOutOfScope(t *testing.T) {
	info, meta := protocolRouteInfo(t, "/v1/messages", constant.ChannelTypeOpenAI, nil, false, false)
	require.Empty(t, info.ProtocolAttemptMode)
	require.Nil(t, meta.ChannelOtherSettings.AdvancedCustom)

	info, _ = protocolRouteInfo(t, "/v1/responses", constant.ChannelTypeCodex, []string{"chat"}, false, false)
	require.Empty(t, info.ProtocolAttemptMode)

	info, _ = protocolRouteInfo(t, "/v1/embeddings", constant.ChannelTypeOpenAI, []string{"chat"}, false, false)
	require.Empty(t, info.ProtocolAttemptMode)
}

func TestApplyChannelRoutingRejectedProtocolNeverFallsBack(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	for _, channelType := range []int{constant.ChannelTypeOpenAI, constant.ChannelTypeAnthropic} {
		for _, path := range []string{"/v1/responses", "/v1/chat/completions"} {
			info := &RelayInfo{RequestURLPath: path}
			meta := &ChannelMeta{
				ChannelType: channelType,
				ChannelOtherSettings: dto.ChannelOtherSettings{
					ChannelRouting: routingfixture.ProtocolTable(channelType, []string{"messages"}, []string{"chat", "responses"}),
				},
			}
			info.applyChannelRouting(c, meta)
			require.Empty(t, info.ProtocolAttemptMode, "%d %s", channelType, path)
			require.Nil(t, meta.ChannelOtherSettings.AdvancedCustom)
		}
	}
}

func TestApplyChannelRoutingStoredTableWins(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	// The retired key says messages native (ignored); the stored table
	// converts Messages to Chat and rejects everything it does not list.
	info := &RelayInfo{RequestURLPath: "/v1/messages"}
	meta := &ChannelMeta{
		ChannelType: constant.ChannelTypeOpenAI,
		ChannelOtherSettings: dto.ChannelOtherSettings{
			RetiredUpstreamProtocols: json.RawMessage(`["messages"]`),
			ChannelRouting: &dto.ChannelRouting{
				Default: dto.ChannelRoutingDefaultReject,
				Routes: []dto.ChannelRoute{{
					AdvancedCustomRoute: dto.ProtocolChatFallbackRoute("/v1/messages", constant.UpstreamProtocolMessages),
					Mode:                dto.ChannelRouteModeProxy,
				}},
			},
		},
	}
	info.applyChannelRouting(c, meta)
	info.ChannelMeta = meta
	require.Equal(t, ProtocolAttemptChatFallback, info.ProtocolAttemptMode)
	require.True(t, info.UsesRouteProxy())
	require.Equal(t, "/v1/chat/completions", meta.ChannelOtherSettings.AdvancedCustom.Routes[0].UpstreamPath)
}
