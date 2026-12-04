package service

import (
	"testing"

	"eflow.local/new-api/dto"
	relaycommon "eflow.local/new-api/relay/common"
	"github.com/stretchr/testify/require"
)

func cacheSplitUsage(total, tokens5m, tokens1h int) *dto.Usage {
	return &dto.Usage{
		PromptTokens:                14,
		CompletionTokens:            36,
		UsageSemantic:               "anthropic",
		PromptTokensDetails:         dto.InputTokenDetails{CachedCreationTokens: total},
		ClaudeCacheCreation5mTokens: tokens5m,
		ClaudeCacheCreation1hTokens: tokens1h,
	}
}

func TestNormalizeCacheCreationUsage(t *testing.T) {
	cases := []struct {
		name            string
		ttl             relaycommon.UpstreamCacheTTL
		total, r5m, r1h int
		want5m, want1h  int
		wantReasons     []string
	}{
		// 2026-11-26 channel 183: same writes labelled both 5m and 1h.
		{"duplicate split", relaycommon.UpstreamCacheTTLUnknown, 334315, 334315, 334315, 334315, 0, []string{"split_exceeds_total"}},
		// 1h far above the total.
		{"1h above total", relaycommon.UpstreamCacheTTLUnknown, 498583, 498583, 11613931, 498583, 0, []string{"split_exceeds_total"}},
		{"1h not requested", relaycommon.UpstreamCacheTTLNo1h, 451233, 0, 451233, 451233, 0, []string{"1h_not_requested"}},
		{"both", relaycommon.UpstreamCacheTTLNo1h, 100, 60, 80, 100, 0, []string{"split_exceeds_total", "1h_not_requested"}},
		{"requested 1h kept", relaycommon.UpstreamCacheTTLHas1h, 451233, 0, 451233, 0, 451233, nil},
		{"unknown body keeps 1h", relaycommon.UpstreamCacheTTLUnknown, 451233, 0, 451233, 0, 451233, nil},
		// A shortfall is left to each pricing path, as before.
		{"shortfall untouched", relaycommon.UpstreamCacheTTLUnknown, 10, 3, 2, 3, 2, nil},
		{"no total untouched", relaycommon.UpstreamCacheTTLUnknown, 0, 7, 9, 7, 9, nil},
		{"no total, 1h not requested", relaycommon.UpstreamCacheTTLNo1h, 0, 7, 9, 16, 0, []string{"1h_not_requested"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			original := cacheSplitUsage(tc.total, tc.r5m, tc.r1h)
			got, audit := normalizeCacheCreationUsage(&relaycommon.RelayInfo{UpstreamCacheTTL: tc.ttl}, original)

			require.Equal(t, tc.want5m, got.ClaudeCacheCreation5mTokens)
			require.Equal(t, tc.want1h, got.ClaudeCacheCreation1hTokens)
			// The caller's usage is never modified.
			require.Equal(t, tc.r5m, original.ClaudeCacheCreation5mTokens)
			require.Equal(t, tc.r1h, original.ClaudeCacheCreation1hTokens)
			if tc.wantReasons == nil {
				require.Nil(t, audit)
				require.Same(t, original, got)
				return
			}
			require.Equal(t, tc.wantReasons, audit["reasons"])
			require.Equal(t, tc.r5m, audit["reported_5m"])
			require.Equal(t, tc.r1h, audit["reported_1h"])
			require.Equal(t, tc.total, audit["reported_total"])
		})
	}
}

func TestNormalizeCacheCreationUsageWithoutSplit(t *testing.T) {
	usage := cacheSplitUsage(500, 0, 0)
	got, audit := normalizeCacheCreationUsage(&relaycommon.RelayInfo{UpstreamCacheTTL: relaycommon.UpstreamCacheTTLNo1h}, usage)
	require.Same(t, usage, got)
	require.Nil(t, audit)

	got, audit = normalizeCacheCreationUsage(nil, nil)
	require.Nil(t, got)
	require.Nil(t, audit)
}

// The tiered expression path bills exactly the normalized split: log 9460542
// (fable-5-2, group 0.7) was charged 66,999,001 quota and is billed 1,960,987
// after the 1h overcount is dropped.
func TestNormalizedCacheSplitTieredParams(t *testing.T) {
	usage, _ := normalizeCacheCreationUsage(&relaycommon.RelayInfo{}, cacheSplitUsage(498583, 498583, 11613931))
	usage.CompletionTokens = 15422
	params := BuildTieredTokenParams(usage, true, map[string]bool{"p": true, "c": true, "cr": true, "cc": true, "cc1h": true})

	require.Equal(t, float64(498583), params.CC)
	require.Equal(t, float64(0), params.CC1h)
	// p*8 + c*40 + cc*10 + cc1h*16 per million, x0.7 group, x500000 quota per unit.
	quota := (params.P*8 + params.C*40 + params.CC*10 + params.CC1h*16) / 1e6 * 0.7 * 500000
	require.InDelta(t, 1960987, quota, 1)
}
