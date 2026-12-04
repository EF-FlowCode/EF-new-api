package ollama

import (
	"testing"

	"eflow.local/new-api/dto"
	relaycommon "eflow.local/new-api/relay/common"
	relayconstant "eflow.local/new-api/relay/constant"
	"github.com/stretchr/testify/require"
)

func TestGetRequestURLSupportsStandardResponses(t *testing.T) {
	info := &relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelBaseUrl: "http://localhost:11434",
		},
		RelayMode: relayconstant.RelayModeResponses,
	}

	url, err := (&Adaptor{}).GetRequestURL(info)
	require.NoError(t, err)
	require.Equal(t, "http://localhost:11434/v1/responses", url)
}

func TestGetRequestURLRejectsResponsesCompact(t *testing.T) {
	info := &relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelBaseUrl: "http://localhost:11434",
		},
		RelayMode: relayconstant.RelayModeResponsesCompact,
	}

	_, err := (&Adaptor{}).GetRequestURL(info)
	require.ErrorContains(t, err, "compact")
}

func TestConvertOpenAIResponsesRequestUsesOpenAICompatiblePayload(t *testing.T) {
	info := &relaycommon.RelayInfo{}
	request := dto.OpenAIResponsesRequest{Model: "test-model"}

	converted, err := (&Adaptor{}).ConvertOpenAIResponsesRequest(nil, info, request)
	require.NoError(t, err)
	require.Equal(t, request, converted)
}

func TestOllamaOpenAIChatSwitch(t *testing.T) {
	newInfo := func(enabled bool, mode int, path string) *relaycommon.RelayInfo {
		return &relaycommon.RelayInfo{
			RelayMode:      mode,
			RequestURLPath: path,
			ChannelMeta: &relaycommon.ChannelMeta{
				ChannelBaseUrl:       "http://localhost:11434",
				ChannelOtherSettings: dto.ChannelOtherSettings{OllamaOpenAIChat: enabled},
			},
		}
	}
	for _, tc := range []struct {
		name    string
		enabled bool
		mode    int
		path    string
		want    string
	}{
		{name: "native chat by default", mode: relayconstant.RelayModeChatCompletions, path: "/v1/chat/completions", want: "http://localhost:11434/api/chat"},
		{name: "openai chat when enabled", enabled: true, mode: relayconstant.RelayModeChatCompletions, path: "/v1/chat/completions", want: "http://localhost:11434/v1/chat/completions"},
		{name: "generate stays native", enabled: true, mode: relayconstant.RelayModeCompletions, path: "/v1/completions", want: "http://localhost:11434/api/generate"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			url, err := (&Adaptor{}).GetRequestURL(newInfo(tc.enabled, tc.mode, tc.path))
			require.NoError(t, err)
			require.Equal(t, tc.want, url)
		})
	}

	request := &dto.GeneralOpenAIRequest{Model: "llama3", Messages: []dto.Message{{Role: "user", Content: "hi"}}}
	converted, err := (&Adaptor{}).ConvertOpenAIRequest(nil, newInfo(true, relayconstant.RelayModeChatCompletions, "/v1/chat/completions"), request)
	require.NoError(t, err)
	_, isOpenAI := converted.(*dto.GeneralOpenAIRequest)
	require.True(t, isOpenAI, "enabled channels must send the OpenAI chat payload")

	native, err := (&Adaptor{}).ConvertOpenAIRequest(nil, newInfo(false, relayconstant.RelayModeChatCompletions, "/v1/chat/completions"), request)
	require.NoError(t, err)
	_, isOpenAI = native.(*dto.GeneralOpenAIRequest)
	require.False(t, isOpenAI, "the default must keep the native Ollama chat payload")
}
