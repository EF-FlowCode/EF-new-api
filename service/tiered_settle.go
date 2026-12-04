package service

import (
	"errors"
	"net/http"

	"eflow.local/new-api/common"
	"eflow.local/new-api/dto"
	"eflow.local/new-api/pkg/billingexpr"
	relaycommon "eflow.local/new-api/relay/common"
	"eflow.local/new-api/setting/billing_setting"
	"eflow.local/new-api/types"
	"github.com/gin-gonic/gin"
)

// TieredResultWrapper wraps billingexpr.TieredResult for use at the service layer.
type TieredResultWrapper = billingexpr.TieredResult

// BuildTieredTokenParams constructs billingexpr.TokenParams from a dto.Usage,
// normalizing P and C so they mean "tokens not separately priced by the
// expression". Sub-categories (cache, image, audio) are only subtracted
// when the expression references them via their own variable.
//
// GPT-format APIs report prompt_tokens / completion_tokens as totals that
// include all sub-categories (cache, image, audio). Claude-format APIs
// report them as text-only. This function normalizes to text-only when
// sub-categories are separately priced.
func BuildTieredTokenParams(usage *dto.Usage, isClaudeUsageSemantic bool, usedVars map[string]bool) billingexpr.TokenParams {
	if usage == nil {
		return billingexpr.TokenParams{}
	}
	p := float64(usage.PromptTokens)
	c := float64(usage.CompletionTokens)
	cr := float64(usage.PromptTokensDetails.CachedTokens)
	cc5m := float64(usage.PromptTokensDetails.CacheCreationTokensTotal())
	cc1h := float64(0)
	cc12h := float64(0)

	if usage.UsageSemantic == "anthropic" {
		// Upstreams may report the cache-write total without a full 5m/1h
		// split; the unlabelled remainder is billed as 5m writes.
		split5m, split1h := NormalizeCacheCreationSplit(
			usage.PromptTokensDetails.CacheCreationTokensTotal(),
			usage.ClaudeCacheCreation5mTokens,
			usage.ClaudeCacheCreation1hTokens,
		)
		cc5m = float64(split5m)
		cc1h = float64(split1h)
	}

	img := float64(usage.PromptTokensDetails.ImageTokens)
	imgCR := imageCacheReadTokens(usage, isClaudeUsageSemantic, usedVars)
	// The image cache subset leaves both the aggregate cache and the image
	// input so the three categories do not overlap.
	cr -= imgCR
	img -= imgCR
	ai := float64(usage.PromptTokensDetails.AudioTokens)
	imgO := float64(usage.CompletionTokenDetails.ImageTokens)
	ao := float64(usage.CompletionTokenDetails.AudioTokens)

	// len = total input context length for tier condition evaluation.
	// Non-Claude: prompt_tokens already includes everything.
	// Claude: input_tokens is text-only, so add cache read + cache creation.
	inputLen := p
	if isClaudeUsageSemantic {
		inputLen = p + cr + cc5m + cc1h
	}

	if !isClaudeUsageSemantic {
		if usedVars["cr"] {
			p -= cr
		}
		// OpenAI 12h cache writes are a subset of the cache-write total. They
		// leave cc only when the expression prices cc12h; otherwise they stay
		// in cc at the cc price, the same as before cc12h existed.
		if usedVars["cc12h"] {
			cc12h = float64(usage.PromptTokensDetails.CacheWrite12hTokens())
			cc5m -= cc12h
			p -= cc12h
		}
		if usedVars["cc"] {
			p -= cc5m
		}
		if usedVars["cc1h"] {
			p -= cc1h
		}
		if usedVars["img"] {
			p -= img
		}
		if usedVars["img_cr"] {
			p -= imgCR
		}
		if usedVars["ai"] {
			p -= ai
		}
		if usedVars["img_o"] {
			c -= imgO
		}
		if usedVars["ao"] {
			c -= ao
		}
	} else {
		// Anthropic input excludes cache reads and writes. When they have no
		// separate price, merge those tokens into the input category instead
		// (upstream f064bffa2 / e9d4d6353): an unpriced 1h write joins cc at
		// 1.6x, an unpriced cc bills as input. Otherwise an expression without
		// cc, e.g. a GPT model reached natively over /v1/messages, bills cache
		// writes at zero.
		if !usedVars["cr"] {
			p += cr
		}
		if !usedVars["cc1h"] {
			cc5m += cc1h * types.ClaudeCacheCreation1hMultiplier
			cc1h = 0
		}
		if !usedVars["cc"] {
			p += cc5m
			cc5m = 0
		}
	}

	// OpenAI cache-write usage reports unadjusted prefix counts, so cr + cc can
	// exceed the prompt and drive the remainder negative. Clamp at zero.
	if p < 0 {
		p = 0
	}
	if c < 0 {
		c = 0
	}

	return billingexpr.TokenParams{
		P:     p,
		C:     c,
		Len:   inputLen,
		CR:    cr,
		CC:    cc5m,
		CC1h:  cc1h,
		CC12h: cc12h,
		Img:   img,
		ImgCR: imgCR,
		ImgO:  imgO,
		AI:    ai,
		AO:    ao,
	}
}

// imageCacheReadTokens returns the cached image tokens an expression pricing
// img_cr bills separately (upstream f362c7c51). Without a valid per-modality
// breakdown it returns 0 and the aggregate cache keeps its usual price; an
// expression that does not reference img_cr is never affected.
func imageCacheReadTokens(usage *dto.Usage, isClaudeUsageSemantic bool, usedVars map[string]bool) float64 {
	if !usedVars["img_cr"] || isClaudeUsageSemantic {
		return 0
	}
	details := usage.PromptTokensDetails.CachedTokensDetails
	if details == nil || details.ImageTokens == nil {
		return 0
	}
	cachedImage := *details.ImageTokens
	cached := usage.PromptTokensDetails.CachedTokens
	image := usage.PromptTokensDetails.ImageTokens
	valid := cachedImage >= 0 && cached >= cachedImage && image >= cachedImage &&
		cached <= usage.PromptTokens && image <= usage.PromptTokens-(cached-cachedImage)
	if valid {
		remaining := cached - cachedImage
		for _, count := range []*int{details.TextTokens, details.AudioTokens} {
			if count == nil {
				continue
			}
			if *count < 0 || *count > remaining {
				valid = false
				break
			}
			remaining -= *count
		}
	}
	if !valid {
		common.SysError("invalid image cache token breakdown; using aggregate cache billing")
		return 0
	}
	return float64(cachedImage)
}

// refreshTieredBillingGroup refreshes only the routing-dependent part of a
// tiered billing snapshot. The expression, request input, and token estimate
// remain frozen for the lifetime of the request.
func refreshTieredBillingGroup(relayInfo *relaycommon.RelayInfo) (*billingexpr.BillingSnapshot, error) {
	if relayInfo == nil || relayInfo.TieredBillingSnapshot == nil {
		return nil, nil
	}
	snap := relayInfo.TieredBillingSnapshot
	if !billing_setting.IsExpressionBillingMode(snap.BillingMode) {
		return nil, nil
	}
	groupRatio := relayInfo.PriceData.GroupRatioInfo.GroupRatio
	if snap.GroupRatio == groupRatio {
		return snap, nil
	}
	estimatedAfterGroup := snap.EstimatedQuotaBeforeGroup * groupRatio
	estimatedQuota, err := billingexpr.QuotaRoundStrict(estimatedAfterGroup)
	if err != nil {
		return nil, err
	}
	snap.GroupRatio = groupRatio
	snap.EstimatedQuotaAfterGroup = estimatedQuota
	// eflow: the reservation target follows the group too. One that cannot be
	// represented is dropped; it must not fail a retry the estimate accepts.
	snap.ReserveQuotaAfterGroup = 0
	if snap.ReserveQuotaBeforeGroup > snap.EstimatedQuotaBeforeGroup {
		if reserveQuota, err := billingexpr.QuotaRoundStrict(snap.ReserveQuotaBeforeGroup * groupRatio); err == nil && reserveQuota > estimatedQuota {
			snap.ReserveQuotaAfterGroup = reserveQuota
		}
	}
	return snap, nil
}

// tieredReserveTarget is the amount to reserve for a tiered request: the
// estimate, or the larger target that assumes the default output tokens.
func tieredReserveTarget(snap *billingexpr.BillingSnapshot) int {
	if snap.ReserveQuotaAfterGroup > snap.EstimatedQuotaAfterGroup {
		return snap.ReserveQuotaAfterGroup
	}
	return snap.EstimatedQuotaAfterGroup
}

// PrepareTieredBillingForSelectedGroup refreshes group-dependent billing
// state before an upstream attempt. A retry that moves to a more expensive
// group raises the reservation before the request is sent; a free initial
// group creates the session only when a paid group is selected.
func PrepareTieredBillingForSelectedGroup(c *gin.Context, relayInfo *relaycommon.RelayInfo) *types.NewAPIError {
	snap, err := refreshTieredBillingGroup(relayInfo)
	if err != nil {
		return types.NewErrorWithStatusCode(
			err,
			types.ErrorCodeModelPriceError,
			http.StatusBadRequest,
			types.ErrOptionWithSkipRetry(),
		)
	}
	if snap == nil {
		return nil
	}
	if snap.GroupRatio == 0 {
		return nil
	}

	// FreeModel describes whether pre-consume was skipped at pricing time. Once
	// a retry selects a paid group, downstream billing must see the paid state.
	relayInfo.PriceData.FreeModel = false
	// eflow: the estimate is what the selected group requires, exactly as
	// before. The target above it (default output tokens for a request without
	// max_tokens) is reserved as far as the balance allows and never rejects.
	if relayInfo.Billing == nil {
		return PreConsumeBillingWithFloor(c, tieredReserveTarget(snap), snap.EstimatedQuotaAfterGroup, relayInfo)
	}
	if err := relayInfo.Billing.Reserve(snap.EstimatedQuotaAfterGroup); err != nil {
		var apiErr *types.NewAPIError
		if errors.As(err, &apiErr) {
			return apiErr
		}
		return types.NewError(err, types.ErrorCodeUpdateDataError, types.ErrOptionWithSkipRetry())
	}
	if session, ok := relayInfo.Billing.(*BillingSession); ok {
		session.ReserveBestEffort(tieredReserveTarget(snap))
	}
	relayInfo.FinalPreConsumedQuota = relayInfo.Billing.GetPreConsumedQuota()
	return nil
}

// TryTieredSettle checks if the request uses expression billing and, if so,
// computes the actual quota using the frozen BillingSnapshot. Returns:
//   - ok=true, quota, result  when tiered billing applies
//   - ok=false, 0, nil        when it doesn't (caller should fall through to existing logic)
func TryTieredSettle(relayInfo *relaycommon.RelayInfo, params billingexpr.TokenParams) (ok bool, quota int, result *billingexpr.TieredResult) {
	snap := relayInfo.TieredBillingSnapshot
	if snap == nil || !billing_setting.IsExpressionBillingMode(snap.BillingMode) {
		return false, 0, nil
	}

	requestInput := billingexpr.RequestInput{}
	if relayInfo.BillingRequestInput != nil {
		requestInput = *relayInfo.BillingRequestInput
	}

	tr, err := billingexpr.ComputeTieredQuotaWithRequest(snap, params, requestInput)
	if err != nil {
		quota = relayInfo.FinalPreConsumedQuota
		if quota <= 0 {
			quota = snap.EstimatedQuotaAfterGroup
		}
		return true, quota, nil
	}
	if tr.Clamp != nil && relayInfo.QuotaClamp == nil {
		relayInfo.QuotaClamp = tr.Clamp
	}

	return true, tr.ActualQuotaAfterGroup, &tr
}
