package claudemessages

import (
	"encoding/json"
	"testing"

	"eflow.local/new-api/relaykit/dto"
	"github.com/stretchr/testify/require"
)

// relaykit 这份 FormatClaudeResponseInfo（Claude → Chat / Responses 等转换流）同样把
// output_tokens_details.thinking_tokens 映射成 reasoning_tokens；5m/1h 分项校正不受影响。
func TestFormatClaudeResponseInfoMapsThinkingTokens(t *testing.T) {
	claudeInfo := &ClaudeResponseInfo{Usage: &dto.Usage{}}
	FormatClaudeResponseInfo(&dto.ClaudeResponse{
		Type: "message_start",
		Message: &dto.ClaudeMediaMessage{Usage: &dto.ClaudeUsage{
			InputTokens:              4,
			OutputTokens:             10,
			OutputTokensDetails:      &dto.ClaudeOutputTokensDetails{ThinkingTokens: 30},
			CacheCreationInputTokens: 20,
			CacheCreation:            &dto.ClaudeCacheCreationUsage{Ephemeral5mInputTokens: 20},
		}},
	}, nil, claudeInfo)
	require.Equal(t, 10, claudeInfo.Usage.CompletionTokenDetails.ReasoningTokens, "bounded by output_tokens")

	FormatClaudeResponseInfo(&dto.ClaudeResponse{
		Type: "message_delta",
		Usage: &dto.ClaudeUsage{
			OutputTokens:        300,
			OutputTokensDetails: &dto.ClaudeOutputTokensDetails{ThinkingTokens: 75},
			CacheCreation:       &dto.ClaudeCacheCreationUsage{Ephemeral1hInputTokens: 20},
		},
	}, nil, claudeInfo)
	require.Equal(t, 300, claudeInfo.Usage.CompletionTokens)
	require.Equal(t, 75, claudeInfo.Usage.CompletionTokenDetails.ReasoningTokens)
	require.Equal(t, 0, claudeInfo.Usage.ClaudeCacheCreation5mTokens)
	require.Equal(t, 20, claudeInfo.Usage.ClaudeCacheCreation1hTokens)

	// 不带分项的 message_delta 保留之前的值；显式 0 覆盖。
	FormatClaudeResponseInfo(&dto.ClaudeResponse{Type: "message_delta", Usage: &dto.ClaudeUsage{OutputTokens: 300}}, nil, claudeInfo)
	require.Equal(t, 75, claudeInfo.Usage.CompletionTokenDetails.ReasoningTokens)
	FormatClaudeResponseInfo(&dto.ClaudeResponse{
		Type:  "message_delta",
		Usage: &dto.ClaudeUsage{OutputTokens: 300, OutputTokensDetails: &dto.ClaudeOutputTokensDetails{}},
	}, nil, claudeInfo)
	require.Equal(t, 0, claudeInfo.Usage.CompletionTokenDetails.ReasoningTokens)
}

// Claude 直通时 usage 会反序列化再序列化，output_tokens_details 不能丢。
func TestClaudeUsageKeepsOutputTokensDetailsOnRoundTrip(t *testing.T) {
	const raw = `{"input_tokens":4,"output_tokens":120,"output_tokens_details":{"thinking_tokens":40}}`
	var usage dto.ClaudeUsage
	require.NoError(t, json.Unmarshal([]byte(raw), &usage))
	require.Equal(t, 40, usage.GetThinkingTokens())
	encoded, err := json.Marshal(&usage)
	require.NoError(t, err)
	require.Contains(t, string(encoded), `"output_tokens_details":{"thinking_tokens":40}`)

	usage.OutputTokensDetails = nil
	encoded, err = json.Marshal(&usage)
	require.NoError(t, err)
	require.NotContains(t, string(encoded), "output_tokens_details")
}
