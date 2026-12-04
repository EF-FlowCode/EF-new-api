package claude

// NormalizeCacheCreationSplit returns the 5m/1h cache-write split billed for a
// reported cache-write total. The total is authoritative whenever it is
// reported:
//   - an unlabelled remainder (5m + 1h < total) is billed as 5m writes;
//   - eflow: a split that exceeds the total (5m + 1h > total) is clamped to it.
//     Some upstreams label the same writes twice (5m = 1h = total), or report a
//     1h count far above the total. The tokens can only be written once, so the
//     overlap is billed at the cheaper 5m price: 5m keeps up to the total and
//     1h keeps what is left.
//
// Without a total (0), the split is returned as reported.
func NormalizeCacheCreationSplit(totalTokens int, tokens5m int, tokens1h int) (int, int) {
	tokens5m, tokens1h = max(tokens5m, 0), max(tokens1h, 0)
	if totalTokens <= 0 {
		return tokens5m, tokens1h
	}
	tokens5m = min(tokens5m, totalTokens)
	tokens1h = min(tokens1h, totalTokens-tokens5m)
	return totalTokens - tokens1h, tokens1h
}
