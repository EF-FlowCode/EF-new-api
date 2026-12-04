package service

import (
	"eflow.local/new-api/dto"
	relaycommon "eflow.local/new-api/relay/common"
)

// normalizeCacheCreationUsage returns the usage settlement bills, with the
// cache-write 5m/1h split corrected, plus an audit record for the log when it
// changed anything (nil otherwise). The caller's usage is never modified.
//
// eflow: two corrections, both toward the cheaper 5m price:
//  1. A split above the reported cache-write total is clamped to it
//     (NormalizeCacheCreationSplit). An upstream labelled the same writes both
//     5m and 1h, or reported 1h writes far above the total, and both halves
//     were billed.
//  2. 1h writes for a request whose upstream body never asked for a 1h TTL
//     (relayInfo.UpstreamCacheTTL == No1h) are billed as 5m writes. Only a
//     scanned body gives that verdict; Unknown keeps the reported split.
func normalizeCacheCreationUsage(relayInfo *relaycommon.RelayInfo, usage *dto.Usage) (*dto.Usage, map[string]any) {
	if usage == nil {
		return nil, nil
	}
	reported5m, reported1h := usage.ClaudeCacheCreation5mTokens, usage.ClaudeCacheCreation1hTokens
	if reported5m == 0 && reported1h == 0 {
		return usage, nil
	}
	total := usage.PromptTokensDetails.CacheCreationTokensTotal()
	tokens5m, tokens1h := reported5m, reported1h
	reasons := make([]string, 0, 2)
	// Only an excess is corrected here. A shortfall keeps the existing
	// behaviour: each pricing path bills the unlabelled remainder itself.
	if total > 0 && reported5m+reported1h > total {
		tokens5m, tokens1h = NormalizeCacheCreationSplit(total, reported5m, reported1h)
		reasons = append(reasons, "split_exceeds_total")
	}
	if tokens1h > 0 && relayInfo != nil && relayInfo.UpstreamCacheTTL == relaycommon.UpstreamCacheTTLNo1h {
		tokens5m += tokens1h
		tokens1h = 0
		reasons = append(reasons, "1h_not_requested")
	}
	if tokens5m == reported5m && tokens1h == reported1h {
		return usage, nil
	}
	normalized := *usage
	normalized.ClaudeCacheCreation5mTokens = tokens5m
	normalized.ClaudeCacheCreation1hTokens = tokens1h
	return &normalized, map[string]any{
		"reported_total": total,
		"reported_5m":    reported5m,
		"reported_1h":    reported1h,
		"reasons":        reasons,
	}
}
