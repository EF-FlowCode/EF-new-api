package model

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestQuotaDataTokenUsed(t *testing.T) {
	t.Run("uses normalized total when provided", func(t *testing.T) {
		params := RecordConsumeLogParams{
			PromptTokens:     100,
			CompletionTokens: 20,
			QuotaDataTokens:  1350,
		}

		require.Equal(t, 1350, quotaDataTokenUsed(params))
	})

	t.Run("preserves legacy caller fallback", func(t *testing.T) {
		params := RecordConsumeLogParams{
			PromptTokens:     100,
			CompletionTokens: 20,
		}

		require.Equal(t, 120, quotaDataTokenUsed(params))
	})
}

func TestQuotaDataCacheTokens(t *testing.T) {
	require.Equal(t, QuotaDataCacheTokens{}, quotaDataCacheTokens(nil))
	require.Equal(t, QuotaDataCacheTokens{Read: 12, Creation: 7}, quotaDataCacheTokens(map[string]any{
		"cache_tokens":          int64(12),
		"cache_creation_tokens": 99,
		"cache_write_tokens":    float64(7),
	}))
	require.Equal(t, QuotaDataCacheTokens{Creation: 5}, quotaDataCacheTokens(map[string]any{
		"cache_tokens":          "bad",
		"cache_creation_tokens": 5,
	}))
}
