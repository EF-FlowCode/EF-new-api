package oairesponses

import (
	"context"
	"testing"

	"eflow.local/new-api/relaykit/dto"
	"eflow.local/new-api/relaykit/relayconvert/convmeta"
	"github.com/stretchr/testify/require"
)

// 新一代 Claude 只收 adaptive 且拒绝采样参数；旧模型保持 budget_tokens。
func TestResponsesReasoningToClaude(t *testing.T) {
	for _, tc := range []struct {
		model, effort, wantType, wantEffort string
		wantBudget                          int
		keepsSampling                       bool
	}{
		{model: "claude-opus-4-7", effort: "high", wantType: "adaptive", wantEffort: "high"},
		{model: "claude-sonnet-5", effort: "minimal", wantType: "adaptive", wantEffort: "low"},
		{model: "claude-opus-5-5", effort: "xhigh", wantType: "adaptive", wantEffort: "xhigh"},
		{model: "claude-opus-5-5", effort: "none"},
		{model: "claude-opus-5-5"},
		{model: "claude-sonnet-4-5", effort: "low", wantType: "enabled", wantBudget: 1280, keepsSampling: true},
		{model: "claude-sonnet-4-5", effort: "medium", wantType: "enabled", wantBudget: 2048, keepsSampling: true},
		{model: "claude-sonnet-4-5", effort: "high", wantType: "enabled", wantBudget: 4096, keepsSampling: true},
		{model: "claude-sonnet-4-5", effort: "xhigh", keepsSampling: true},
	} {
		t.Run(tc.model+"/"+tc.effort, func(t *testing.T) {
			maxTokens, sampling := uint(8192), 0.3
			req := &dto.OpenAIResponsesRequest{Model: tc.model, Input: mustRawMessage(t, "hi"), MaxOutputTokens: &maxTokens, Temperature: &sampling, TopP: &sampling}
			if tc.effort != "" {
				req.Reasoning = &dto.Reasoning{Effort: tc.effort}
			}
			got, err := OpenAIResponsesRequestToClaudeMessages(context.Background(), &convmeta.Values{}, req)
			require.NoError(t, err)
			require.Equal(t, maxTokens, *got.MaxTokens)
			require.Equal(t, tc.keepsSampling, got.Temperature != nil)
			require.Equal(t, tc.keepsSampling, got.TopP != nil)
			if tc.wantType == "" {
				require.Nil(t, got.Thinking)
				require.Empty(t, got.OutputConfig)
				return
			}
			require.NotNil(t, got.Thinking)
			require.Equal(t, tc.wantType, got.Thinking.Type)
			if tc.wantBudget == 0 {
				require.Nil(t, got.Thinking.BudgetTokens)
				require.JSONEq(t, `{"effort":"`+tc.wantEffort+`"}`, string(got.OutputConfig))
				return
			}
			require.Equal(t, tc.wantBudget, *got.Thinking.BudgetTokens)
			require.Empty(t, got.OutputConfig)
		})
	}
}

// 工具结果里的内容数组转成 Claude 内容块，不能原样发 input_* 类型，也不能把 base64 当文字。
func TestResponsesToolOutputToClaudeBlocks(t *testing.T) {
	useFakeGeminiMediaResolver(t)
	text := func(s string) map[string]any { return map[string]any{"type": "text", "text": s} }
	media := func(kind, mime, data string) map[string]any {
		return map[string]any{"type": kind, "source": map[string]any{"type": "base64", "media_type": mime, "data": data}}
	}
	part := func(kind, key, value string) map[string]any { return map[string]any{"type": kind, key: value} }
	for _, tc := range []struct {
		name   string
		output any
		want   any
	}{
		{"string", "done", "done"},
		{"missing", nil, ""},
		{"text and media", []any{part("input_text", "text", "shot"), part("input_image", "image_url", "https://e.com/a.png"), part("input_file", "file_url", "https://e.com/a.pdf"), part("input_file", "file_url", "https://e.com/a.txt")},
			[]any{text("shot"), media("image", "image/png", "UE5H"), media("document", "application/pdf", "UERG"), text("hello")}},
		{"unusable media keeps a label", []any{part("input_image", "image_url", "https://e.com/fail"), part("input_audio", "data", "x.wav"), part("input_file", "file_id", "f")},
			[]any{text("[image]"), text("[audio]"), text("[file]")}},
		{"unknown part stays text", []any{part("custom", "x", "y")}, `[{"type":"custom","x":"y"}]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := trailingAssistantRequest(t, []map[string]any{userTurn, pendingToolCall, {"type": "function_call_output", "call_id": "call_1", "output": tc.output}})
			got, err := OpenAIResponsesRequestToClaudeMessages(context.Background(), &convmeta.Values{}, req)
			require.NoError(t, err)
			blocks := got.Messages[2].Content.([]dto.ClaudeMediaMessage)
			require.Len(t, blocks, 1)
			require.Equal(t, "call_1", blocks[0].ToolUseId)
			require.JSONEq(t, mustJSON(t, tc.want), mustJSON(t, blocks[0].Content))
		})
	}
}
