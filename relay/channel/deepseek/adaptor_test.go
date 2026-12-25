package deepseek

import (
	"testing"

	"eflow.local/new-api/dto"
	"eflow.local/new-api/internal/testconfig"
	relaycommon "eflow.local/new-api/relay/common"
	"github.com/stretchr/testify/require"
)

func TestDeepSeekFlashThinkingLevels(t *testing.T) {
	for _, tc := range []struct{ suffix, thinking, effort, responses string }{
		{"-none", "disabled", "", "none"}, {"-low", "enabled", "low", "low"}, {"-max", "enabled", "max", "max"},
	} {
		for _, base := range []string{"deepseek-flash", "deepseek-v4-flash", "deepseek-v4-pro"} {
			model := base + tc.suffix
			require.Contains(t, ModelList, model)
			info := &relaycommon.RelayInfo{}
			chat := &dto.GeneralOpenAIRequest{Model: model}
			require.NoError(t, applyDeepSeekV4OpenAIThinkingSuffix(info, chat))
			require.Equal(t, base, chat.Model)
			require.Equal(t, tc.effort, chat.ReasoningEffort)
			require.JSONEq(t, `{"type":"`+tc.thinking+`"}`, string(chat.THINKING))
			claude := &dto.ClaudeRequest{Model: model}
			require.NoError(t, applyDeepSeekV4ClaudeThinkingSuffix(info, claude))
			require.Equal(t, base, claude.Model)
			require.Equal(t, tc.thinking, claude.Thinking.Type)
			if tc.effort == "" {
				require.Empty(t, claude.OutputConfig)
			} else {
				require.JSONEq(t, `{"effort":"`+tc.effort+`"}`, string(claude.OutputConfig))
			}
			responses := &dto.OpenAIResponsesRequest{Model: model}
			applyDeepSeekV4ResponsesThinkingSuffix(info, responses)
			require.Equal(t, base, responses.Model)
			require.Equal(t, tc.responses, responses.Reasoning.Effort)
		}
	}
	for _, model := range []string{"deepseek-flash", "deepseek-chat-low", "vendor/deepseek-flash-max"} {
		chat := &dto.GeneralOpenAIRequest{Model: model}
		require.NoError(t, applyDeepSeekV4OpenAIThinkingSuffix(nil, chat))
		require.Equal(t, model, chat.Model)
		require.Empty(t, chat.THINKING)
	}
}

func TestApplyDeepSeekV4ResponsesThinkingSuffix(t *testing.T) {
	for _, test := range []struct {
		name   string
		model  string
		effort string
	}{
		{name: "disable thinking", model: "deepseek-v4-0324-none", effort: "none"},
		{name: "maximum thinking", model: "deepseek-v4-0324-max", effort: "max"},
	} {
		t.Run(test.name, func(t *testing.T) {
			info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: test.model}}
			request := dto.OpenAIResponsesRequest{Model: test.model}

			applyDeepSeekV4ResponsesThinkingSuffix(info, &request)

			if request.Model != "deepseek-v4-0324" || request.Reasoning == nil || request.Reasoning.Effort != test.effort {
				t.Fatalf("unexpected request after suffix conversion: %+v", request)
			}
			if info.UpstreamModelName != "deepseek-v4-0324" || info.ReasoningEffort != test.effort {
				t.Fatalf("unexpected relay info after suffix conversion: %+v", info)
			}
		})
	}
}

func TestDeepSeekV4SuffixKeptForReservedModel(t *testing.T) {
	testconfig.Set(t, "global", map[string]string{"thinking_model_blacklist": `["deepseek-v4-0324-max"]`})

	info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "deepseek-v4-0324-max"}}
	chat := &dto.GeneralOpenAIRequest{Model: "deepseek-v4-0324-max"}
	if err := applyDeepSeekV4OpenAIThinkingSuffix(info, chat); err != nil {
		t.Fatal(err)
	}
	responses := dto.OpenAIResponsesRequest{Model: "deepseek-v4-0324-max"}
	applyDeepSeekV4ResponsesThinkingSuffix(info, &responses)

	if chat.Model != "deepseek-v4-0324-max" || chat.ReasoningEffort != "" || responses.Model != "deepseek-v4-0324-max" || responses.Reasoning != nil {
		t.Fatalf("reserved model suffix must pass through: chat=%+v responses=%+v", chat, responses)
	}
	if info.UpstreamModelName != "deepseek-v4-0324-max" {
		t.Fatalf("upstream model name changed: %q", info.UpstreamModelName)
	}
}

func TestConvertOpenAIRequestMapsDeveloperRoleToSystem(t *testing.T) {
	info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "deepseek-chat"}}
	request := &dto.GeneralOpenAIRequest{
		Model: "deepseek-chat",
		Messages: []dto.Message{
			{Role: "developer", Content: "be brief"},
			{Role: "user", Content: "hi"},
		},
	}
	got, err := (&Adaptor{}).ConvertOpenAIRequest(nil, info, request)
	if err != nil {
		t.Fatal(err)
	}
	converted := got.(*dto.GeneralOpenAIRequest)
	if converted.Messages[0].Role != "system" || converted.Messages[1].Role != "user" {
		t.Fatalf("unexpected roles: %q %q", converted.Messages[0].Role, converted.Messages[1].Role)
	}
}
