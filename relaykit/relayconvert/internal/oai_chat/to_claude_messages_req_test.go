package oaichat

import (
	"context"
	"encoding/json"
	"testing"

	"eflow.local/new-api/relaykit/dto"
	kitutil "eflow.local/new-api/relaykit/relayconvert/kitutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOpenAIChatRequestToClaudeMessagesStopSequences(t *testing.T) {
	tests := []struct {
		name string
		stop any
		want []string
	}{
		{name: "string", stop: "END", want: []string{"END"}},
		{name: "empty string", stop: "", want: []string{""}},
		{name: "string slice", stop: []string{"END", ""}, want: []string{"END", ""}},
		{name: "mixed slice", stop: []any{"END", 1, nil, "", "STOP"}, want: []string{"END", "", "STOP"}},
		{name: "non-string slice", stop: []any{1, nil}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			maxTokens := uint(16)
			got, err := OpenAIChatRequestToClaudeMessages(context.Background(), nil, dto.GeneralOpenAIRequest{
				Model:     "claude-test",
				MaxTokens: &maxTokens,
				Messages:  []dto.Message{{Role: "user", Content: "hello"}},
				Stop:      tt.stop,
			})
			require.NoError(t, err)
			require.NotNil(t, got)
			if len(tt.want) == 0 {
				assert.Empty(t, got.StopSequences)
				return
			}
			assert.Equal(t, tt.want, got.StopSequences)
		})
	}
}

func TestOpenAIChatRequestToClaudeMessagesNormalizesToolInputSchema(t *testing.T) {
	tests := []struct {
		name       string
		parameters json.RawMessage
		wantSchema map[string]any
	}{
		{
			name:       "omitted parameters",
			parameters: nil,
			wantSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			name:       "missing type and properties",
			parameters: json.RawMessage(`{"additionalProperties":false}`),
			wantSchema: map[string]any{
				"type":                 "object",
				"properties":           map[string]any{},
				"additionalProperties": false,
			},
		},
		{
			name:       "non-string type",
			parameters: json.RawMessage(`{"type":123,"properties":{}}`),
			wantSchema: map[string]any{"type": 123, "properties": map[string]any{}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			maxTokens := uint(1024)
			got, err := OpenAIChatRequestToClaudeMessages(context.Background(), nil, dto.GeneralOpenAIRequest{
				Model:     "claude-test",
				MaxTokens: &maxTokens,
				Messages:  []dto.Message{{Role: "user", Content: "Call the tool."}},
				Tools: []dto.ToolCallRequest{{
					Type: "function",
					Function: dto.FunctionRequest{
						Name:        "get_current_time",
						Description: "Get the current time",
						Parameters:  tt.parameters,
					},
				}},
			})

			require.NoError(t, err)
			tools, ok := got.Tools.([]any)
			require.True(t, ok)
			require.Len(t, tools, 1)
			tool, ok := tools[0].(*dto.Tool)
			require.True(t, ok)
			assert.Equal(t, "get_current_time", tool.Name)
			wantSchema, err := kitutil.Marshal(tt.wantSchema)
			require.NoError(t, err)
			assert.JSONEq(t, string(wantSchema), string(tool.InputSchema))
		})
	}
}

func TestOpenAIChatRequestToClaudeMessagesOmitsEmptyTools(t *testing.T) {
	maxTokens := uint(1024)
	got, err := OpenAIChatRequestToClaudeMessages(context.Background(), nil, dto.GeneralOpenAIRequest{
		Model:     "claude-test",
		MaxTokens: &maxTokens,
		Messages:  []dto.Message{{Role: "user", Content: "hello"}},
	})
	require.NoError(t, err)
	assert.Nil(t, got.Tools)
}

// TestOpenAIChatRequestToClaudeMessagesEffortSuffixMatchesModel covers the
// effort suffix path: a level the model does not accept is sent at the
// nearest one it does instead of reaching the upstream and failing with 400.
func TestOpenAIChatRequestToClaudeMessagesEffortSuffixMatchesModel(t *testing.T) {
	tests := []struct {
		model      string
		wantModel  string
		wantEffort string
	}{
		{model: "claude-opus-4-6-xhigh", wantModel: "claude-opus-4-6", wantEffort: "max"},
		{model: "claude-opus-4-6-minimal", wantModel: "claude-opus-4-6", wantEffort: "low"},
		{model: "claude-opus-4-7-xhigh", wantModel: "claude-opus-4-7", wantEffort: "xhigh"},
		{model: "claude-opus-4-8-high", wantModel: "claude-opus-4-8", wantEffort: "high"},
	}
	for _, tt := range tests {
		t.Run(tt.model, func(t *testing.T) {
			maxTokens := uint(1024)
			got, err := OpenAIChatRequestToClaudeMessages(context.Background(), nil, dto.GeneralOpenAIRequest{
				Model:     tt.model,
				MaxTokens: &maxTokens,
				Messages:  []dto.Message{{Role: "user", Content: "hello"}},
			})
			require.NoError(t, err)
			assert.Equal(t, tt.wantModel, got.Model)
			assert.JSONEq(t, `{"effort":"`+tt.wantEffort+`"}`, string(got.OutputConfig))
		})
	}
}

func TestOpenAIChatRequestToClaudeMessagesMergesAdjacentAssistantToolCalls(t *testing.T) {
	toolCall := func(id string) []dto.ToolCallRequest {
		return []dto.ToolCallRequest{{
			ID:       id,
			Type:     "function",
			Function: dto.FunctionRequest{Name: "lookup_" + id, Arguments: `{"q":"` + id + `"}`},
		}}
	}
	assistant := func(content any, toolCalls []dto.ToolCallRequest) dto.Message {
		message := dto.Message{Role: "assistant", Content: content}
		if toolCalls != nil {
			message.SetToolCalls(toolCalls)
		}
		return message
	}

	tests := []struct {
		name         string
		messages     []dto.Message
		wantTexts    []string
		wantToolUses []string
	}{
		{
			name: "both assistants have tool calls",
			messages: []dto.Message{
				{Role: "user", Content: "Look up a and b."},
				assistant("", toolCall("call_a")),
				assistant("", toolCall("call_b")),
				{Role: "tool", ToolCallId: "call_a", Content: "result a"},
				{Role: "tool", ToolCallId: "call_b", Content: "result b"},
			},
			wantTexts:    []string{"..."},
			wantToolUses: []string{"call_a", "call_b"},
		},
		{
			name: "tool calls followed by plain text",
			messages: []dto.Message{
				{Role: "user", Content: "Look up a."},
				assistant(nil, toolCall("call_a")),
				assistant("Checking a.", nil),
				{Role: "tool", ToolCallId: "call_a", Content: "result a"},
			},
			wantTexts:    []string{"Checking a."},
			wantToolUses: []string{"call_a"},
		},
		{
			name: "literal ellipsis with tool calls is preserved",
			messages: []dto.Message{
				{Role: "user", Content: "Look up a and b."},
				assistant("...", toolCall("call_a")),
				assistant("Checking b.", toolCall("call_b")),
				{Role: "tool", ToolCallId: "call_a", Content: "result a"},
				{Role: "tool", ToolCallId: "call_b", Content: "result b"},
			},
			wantTexts:    []string{"... Checking b."},
			wantToolUses: []string{"call_a", "call_b"},
		},
		{
			name: "literal ellipsis replacing a placeholder survives the next merge",
			messages: []dto.Message{
				{Role: "user", Content: "Look up a."},
				assistant(nil, toolCall("call_a")),
				assistant("...", nil),
				assistant("Checking a.", nil),
				{Role: "tool", ToolCallId: "call_a", Content: "result a"},
			},
			wantTexts:    []string{"... Checking a."},
			wantToolUses: []string{"call_a"},
		},
		{
			name: "literal ellipsis before tool calls survives repeated merges",
			messages: []dto.Message{
				{Role: "user", Content: "Look up a."},
				assistant("...", nil),
				assistant("", toolCall("call_a")),
				assistant("Checking a.", nil),
				{Role: "tool", ToolCallId: "call_a", Content: "result a"},
			},
			wantTexts:    []string{"... Checking a."},
			wantToolUses: []string{"call_a"},
		},
		{
			name: "three tool-only assistants keep one placeholder",
			messages: []dto.Message{
				{Role: "user", Content: "Look up a, b and c."},
				assistant(nil, toolCall("call_a")),
				assistant("", toolCall("call_b")),
				assistant("", toolCall("call_c")),
				{Role: "tool", ToolCallId: "call_a", Content: "result a"},
				{Role: "tool", ToolCallId: "call_b", Content: "result b"},
				{Role: "tool", ToolCallId: "call_c", Content: "result c"},
			},
			wantTexts:    []string{"..."},
			wantToolUses: []string{"call_a", "call_b", "call_c"},
		},
		{
			name: "both assistants are plain text",
			messages: []dto.Message{
				{Role: "user", Content: "Hello."},
				assistant("First.", nil),
				assistant("Second.", nil),
			},
			wantTexts: []string{"First. Second."},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			maxTokens := uint(1024)
			got, err := OpenAIChatRequestToClaudeMessages(context.Background(), nil, dto.GeneralOpenAIRequest{
				Model:     "claude-test",
				MaxTokens: &maxTokens,
				Messages:  tt.messages,
			})
			require.NoError(t, err)

			var wantToolResults []dto.ClaudeMediaMessage
			for _, message := range tt.messages {
				if message.Role == "tool" {
					wantToolResults = append(wantToolResults, dto.ClaudeMediaMessage{
						Type:      "tool_result",
						ToolUseId: message.ToolCallId,
						Content:   message.Content,
					})
				}
			}
			if len(wantToolResults) > 0 {
				require.Len(t, got.Messages, 3)
				assert.Equal(t, "user", got.Messages[2].Role)
				assert.Equal(t, wantToolResults, got.Messages[2].Content)
			} else {
				require.Len(t, got.Messages, 2)
			}
			assert.Equal(t, "assistant", got.Messages[1].Role)

			var texts, toolUses []string
			switch content := got.Messages[1].Content.(type) {
			case string:
				texts = append(texts, content)
			case []dto.ClaudeMediaMessage:
				for _, block := range content {
					switch block.Type {
					case "text":
						texts = append(texts, block.GetText())
					case "tool_use":
						toolUses = append(toolUses, block.Id)
						assert.Equal(t, "lookup_"+block.Id, block.Name)
						assert.Equal(t, map[string]any{"q": block.Id}, block.Input)
					}
				}
			default:
				require.Failf(t, "unexpected assistant content type", "%T", content)
			}
			assert.Equal(t, tt.wantTexts, texts)
			assert.Equal(t, tt.wantToolUses, toolUses)
		})
	}
}

// 新一代 Claude（Opus 4.7 起、5.x）拒绝 thinking.type="enabled"：reasoning_effort
// 与 OpenRouter reasoning 必须改发 adaptive，旧模型保持 budget_tokens。
func TestOpenAIChatRequestToClaudeMessagesReasoningOnAdaptiveOnlyModels(t *testing.T) {
	temperature := 0.3
	tests := []struct {
		name       string
		model      string
		effort     string
		reasoning  string
		wantType   string
		wantEffort string
		wantBudget int
	}{
		{name: "opus 4.7 effort high", model: "claude-opus-4-7", effort: "high", wantType: "adaptive", wantEffort: "high"},
		{name: "sonnet 5 effort low", model: "claude-sonnet-5", effort: "low", wantType: "adaptive", wantEffort: "low"},
		{name: "opus 4.7 effort minimal maps to low", model: "claude-opus-4-7", effort: "minimal", wantType: "adaptive", wantEffort: "low"},
		{name: "opus 4.7 openrouter max_tokens", model: "claude-opus-4-7", reasoning: `{"max_tokens":2048}`, wantType: "adaptive"},
		{name: "opus 4.7 openrouter effort", model: "claude-opus-4-7", reasoning: `{"effort":"medium"}`, wantType: "adaptive", wantEffort: "medium"},
		{name: "sonnet 4.5 effort keeps budget", model: "claude-sonnet-4-5", effort: "medium", wantType: "enabled", wantBudget: 2048},
		{name: "sonnet 4.5 openrouter keeps budget", model: "claude-sonnet-4-5", reasoning: `{"max_tokens":3000}`, wantType: "enabled", wantBudget: 3000},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			maxTokens := uint(8192)
			request := dto.GeneralOpenAIRequest{
				Model:           tt.model,
				MaxTokens:       &maxTokens,
				Temperature:     &temperature,
				ReasoningEffort: tt.effort,
				Messages:        []dto.Message{{Role: "user", Content: "hello"}},
			}
			if tt.reasoning != "" {
				request.Reasoning = []byte(tt.reasoning)
			}
			got, err := OpenAIChatRequestToClaudeMessages(context.Background(), nil, request)
			require.NoError(t, err)
			require.NotNil(t, got.Thinking)
			assert.Equal(t, tt.wantType, got.Thinking.Type)
			if tt.wantType == "adaptive" {
				assert.Nil(t, got.Thinking.BudgetTokens)
				assert.Nil(t, got.Temperature)
				if tt.wantEffort != "" {
					assert.JSONEq(t, `{"effort":"`+tt.wantEffort+`"}`, string(got.OutputConfig))
				} else {
					assert.Empty(t, got.OutputConfig)
				}
				return
			}
			require.NotNil(t, got.Thinking.BudgetTokens)
			assert.Equal(t, tt.wantBudget, *got.Thinking.BudgetTokens)
		})
	}
}
