package claude

import (
	"testing"

	"eflow.local/new-api/dto"
	"github.com/stretchr/testify/require"
)

// eflow: an upstream reported the same cache writes as 5m in message_start and
// as 1h in message_delta. Merging field by field kept both and billed twice;
// the delta's split must replace the start's split as a unit.
func TestFormatClaudeResponseInfoDeltaSplitReplacesStartSplit(t *testing.T) {
	claudeInfo := &ClaudeResponseInfo{Usage: &dto.Usage{}}
	FormatClaudeResponseInfo(&dto.ClaudeResponse{
		Type: "message_start",
		Message: &dto.ClaudeMediaMessage{Usage: &dto.ClaudeUsage{
			InputTokens:              14,
			CacheCreationInputTokens: 334315,
			CacheCreation:            &dto.ClaudeCacheCreationUsage{Ephemeral5mInputTokens: 334315},
		}},
	}, nil, claudeInfo)
	FormatClaudeResponseInfo(&dto.ClaudeResponse{
		Type: "message_delta",
		Usage: &dto.ClaudeUsage{
			OutputTokens:  36,
			CacheCreation: &dto.ClaudeCacheCreationUsage{Ephemeral1hInputTokens: 334315},
		},
	}, nil, claudeInfo)

	require.Equal(t, 334315, claudeInfo.Usage.PromptTokensDetails.CachedCreationTokens)
	require.Equal(t, 0, claudeInfo.Usage.ClaudeCacheCreation5mTokens)
	require.Equal(t, 334315, claudeInfo.Usage.ClaudeCacheCreation1hTokens)
}

// The OpenAI-style usage built from Claude usage counts cache writes from the
// reported total, not from a split that exceeds it.
func TestBuildOpenAIStyleUsageClampsCacheSplitToTotal(t *testing.T) {
	usage := buildOpenAIStyleUsageFromClaudeUsage(&dto.Usage{
		PromptTokens:                14,
		CompletionTokens:            36,
		PromptTokensDetails:         dto.InputTokenDetails{CachedCreationTokens: 334315},
		ClaudeCacheCreation5mTokens: 334315,
		ClaudeCacheCreation1hTokens: 334315,
	})

	require.Equal(t, 334315, usage.ClaudeCacheCreation5mTokens)
	require.Equal(t, 0, usage.ClaudeCacheCreation1hTokens)
	require.Equal(t, 14+334315, usage.PromptTokens)
	require.Equal(t, 14+334315+36, usage.TotalTokens)
}
