package claudemessages

import (
	"testing"

	"eflow.local/new-api/relaykit/dto"
	"github.com/stretchr/testify/require"
)

// eflow: mirrors relay/channel/claude — the delta's 5m/1h split replaces the
// start's split as a unit instead of keeping one field from each event.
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

	require.Equal(t, 0, claudeInfo.Usage.ClaudeCacheCreation5mTokens)
	require.Equal(t, 334315, claudeInfo.Usage.ClaudeCacheCreation1hTokens)
	billing := claudeInfo.Usage.BillingUsage
	require.NotNil(t, billing)
	require.NotNil(t, billing.ClaudeUsage.CacheCreation)
	require.Equal(t, 0, billing.ClaudeUsage.CacheCreation.Ephemeral5mInputTokens)
	require.Equal(t, 334315, billing.ClaudeUsage.CacheCreation.Ephemeral1hInputTokens)
}

// A delta without a split keeps the split message_start reported.
func TestFormatClaudeResponseInfoDeltaWithoutSplitKeepsStartSplit(t *testing.T) {
	claudeInfo := &ClaudeResponseInfo{Usage: &dto.Usage{}}
	FormatClaudeResponseInfo(&dto.ClaudeResponse{
		Type: "message_start",
		Message: &dto.ClaudeMediaMessage{Usage: &dto.ClaudeUsage{
			CacheCreationInputTokens: 30,
			CacheCreation:            &dto.ClaudeCacheCreationUsage{Ephemeral5mInputTokens: 10, Ephemeral1hInputTokens: 20},
		}},
	}, nil, claudeInfo)
	FormatClaudeResponseInfo(&dto.ClaudeResponse{
		Type:  "message_delta",
		Usage: &dto.ClaudeUsage{OutputTokens: 5},
	}, nil, claudeInfo)

	require.Equal(t, 10, claudeInfo.Usage.ClaudeCacheCreation5mTokens)
	require.Equal(t, 20, claudeInfo.Usage.ClaudeCacheCreation1hTokens)
}

func TestUsageFromClaudeUsageCountsCacheWritesFromTotal(t *testing.T) {
	usage := UsageFromClaudeUsage(&dto.Usage{
		PromptTokens:                14,
		CompletionTokens:            36,
		PromptTokensDetails:         dto.InputTokenDetails{CachedCreationTokens: 498583},
		ClaudeCacheCreation5mTokens: 498583,
		ClaudeCacheCreation1hTokens: 11613931,
	})

	require.Equal(t, 498583, usage.ClaudeCacheCreation5mTokens)
	require.Equal(t, 0, usage.ClaudeCacheCreation1hTokens)
	require.Equal(t, 498583, usage.PromptTokensDetails.CacheWriteTokens)
	require.Equal(t, 14+498583, usage.PromptTokens)
}
