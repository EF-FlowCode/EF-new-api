package service

import (
	"fmt"
	"math"
	"strings"
	"time"

	"eflow.local/new-api/common"
	"eflow.local/new-api/constant"
	"eflow.local/new-api/dto"
	"eflow.local/new-api/logger"
	"eflow.local/new-api/model"
	"eflow.local/new-api/pkg/billingbreakdown"
	"eflow.local/new-api/pkg/billingexpr"
	perfmetrics "eflow.local/new-api/pkg/perf_metrics"
	relaycommon "eflow.local/new-api/relay/common"
	relayconstant "eflow.local/new-api/relay/constant"
	"eflow.local/new-api/setting/operation_setting"
	"eflow.local/new-api/types"

	gopool "eflow.local/new-api/internal/drainpool"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
)

type textQuotaSummary struct {
	PromptTokens          int
	CompletionTokens      int
	TotalTokens           int
	QuotaDataTokens       int
	CacheTokens           int
	CacheCreationTokens   int
	CacheCreationTokens5m int
	CacheCreationTokens1h int
	// CacheCreationTokens12h is the OpenAI 12h subset of CacheCreationTokens.
	// Ratio billing still prices it at the cache-creation ratio; it is kept
	// for the log display and for expressions that price cc12h.
	CacheCreationTokens12h int
	// ImageCacheTokens is the image cache subset an expression billed at its
	// img_cr price; it is part of CacheTokens.
	ImageCacheTokens         int
	ImageInputTokens         int
	ImageOutputTokens        int
	AudioTokens              int
	ModelName                string
	TokenName                string
	UseTimeSeconds           int64
	CompletionRatio          float64
	CacheRatio               float64
	ImageRatio               float64
	ModelRatio               float64
	GroupRatio               float64
	ModelPrice               float64
	QuotaPerUnit             float64
	CacheCreationRatio       float64
	CacheCreationRatio5m     float64
	CacheCreationRatio1h     float64
	Quota                    int
	IsClaudeUsageSemantic    bool
	UsageSemantic            string
	WebSearchPrice           float64
	WebSearchCallCount       int
	ClaudeWebSearchPrice     float64
	ClaudeWebSearchCallCount int
	FileSearchPrice          float64
	FileSearchCallCount      int
	AudioInputPrice          float64
	ImageGenerationCallPrice float64
	ToolCallSurchargeQuota   decimal.Decimal
	// eflow: 工具调用费的逐项明细（金额未乘分组倍率）与本次计费明细，写进 other.billing_breakdown。
	ToolCallItems []billingbreakdown.Item
	Breakdown     *billingbreakdown.Breakdown
}

// billableTokens 返回参与"能否扣费"判断的 token 数。Claude 语义下 input_tokens
// 不含缓存读写，全缓存命中的请求输入、输出可以都是 0，但缓存读写仍要计费，
// 所以把缓存 token 一并算进来；OpenAI 语义的 prompt_tokens 已含缓存，不重复加。
func (s *textQuotaSummary) billableTokens() int {
	if s.IsClaudeUsageSemantic {
		return s.TotalTokens + s.CacheTokens + cacheWriteTokensTotal(*s)
	}
	return s.TotalTokens
}

// hasBillableUsage 判断本次请求是否应当扣费（上游没报任何用量时按 0 结算并退回预扣）。
func (s *textQuotaSummary) hasBillableUsage() bool {
	return s.billableTokens() > 0
}

func cacheWriteTokensTotal(summary textQuotaSummary) int {
	if summary.CacheCreationTokens5m > 0 || summary.CacheCreationTokens1h > 0 {
		splitCacheWriteTokens := summary.CacheCreationTokens5m + summary.CacheCreationTokens1h
		if summary.CacheCreationTokens > splitCacheWriteTokens {
			return summary.CacheCreationTokens
		}
		return splitCacheWriteTokens
	}
	return summary.CacheCreationTokens
}

func normalizedTextTotalTokens(summary textQuotaSummary, cacheTokensSeparated bool) int {
	totalTokens := summary.PromptTokens + summary.CompletionTokens
	if cacheTokensSeparated {
		totalTokens += summary.CacheTokens + cacheWriteTokensTotal(summary)
	}
	return totalTokens
}

func isLegacyClaudeDerivedOpenAIUsage(relayInfo *relaycommon.RelayInfo, usage *dto.Usage) bool {
	if relayInfo == nil || usage == nil {
		return false
	}
	if relayInfo.GetFinalRequestRelayFormat() == types.RelayFormatClaude {
		return false
	}
	if usage.UsageSource != "" || usage.UsageSemantic != "" {
		return false
	}
	return usage.ClaudeCacheCreation5mTokens > 0 || usage.ClaudeCacheCreation1hTokens > 0
}

func calculateTextToolCallSurcharge(ctx *gin.Context, relayInfo *relaycommon.RelayInfo, summary *textQuotaSummary) decimal.Decimal {
	dGroupRatio := decimal.NewFromFloat(summary.GroupRatio)
	dQuotaPerUnit := decimal.NewFromFloat(summary.QuotaPerUnit)

	var surcharge decimal.Decimal

	if relayInfo.ResponsesUsageInfo != nil {
		// The GA "web_search" tool and the legacy preview are priced separately;
		// a request declares one of them and calls are credited to that one.
		webSearchName := dto.BuildInToolWebSearch
		webSearchTool, exists := relayInfo.ResponsesUsageInfo.BuiltInTools[webSearchName]
		if !exists || webSearchTool == nil || webSearchTool.CallCount == 0 {
			webSearchName = dto.BuildInToolWebSearchPreview
			webSearchTool, exists = relayInfo.ResponsesUsageInfo.BuiltInTools[webSearchName]
		}
		if exists && webSearchTool != nil && webSearchTool.CallCount > 0 {
			summary.WebSearchCallCount = webSearchTool.CallCount
			summary.WebSearchPrice = operation_setting.GetToolPriceForModel(webSearchName, summary.ModelName)
			summary.ToolCallItems = append(summary.ToolCallItems, billingbreakdown.CountItem("web_search", "Web Search", billingbreakdown.UnitCalls, float64(webSearchTool.CallCount), summary.WebSearchPrice, 1000))
			surcharge = surcharge.Add(decimal.NewFromFloat(summary.WebSearchPrice).
				Mul(decimal.NewFromInt(int64(webSearchTool.CallCount))).
				Div(decimal.NewFromInt(1000)).
				Mul(dGroupRatio).
				Mul(dQuotaPerUnit))
		}
	} else if strings.HasSuffix(summary.ModelName, "search-preview") {
		summary.WebSearchCallCount = 1
		summary.WebSearchPrice = operation_setting.GetToolPriceForModel("web_search_preview", summary.ModelName)
		summary.ToolCallItems = append(summary.ToolCallItems, billingbreakdown.CountItem("web_search", "Web Search", billingbreakdown.UnitCalls, 1, summary.WebSearchPrice, 1000))
		surcharge = surcharge.Add(decimal.NewFromFloat(summary.WebSearchPrice).
			Div(decimal.NewFromInt(1000)).
			Mul(dGroupRatio).
			Mul(dQuotaPerUnit))
	}

	summary.ClaudeWebSearchCallCount = ctx.GetInt("claude_web_search_requests")
	if summary.ClaudeWebSearchCallCount > 0 {
		summary.ClaudeWebSearchPrice = operation_setting.GetToolPrice("web_search")
		summary.ToolCallItems = append(summary.ToolCallItems, billingbreakdown.CountItem("web_search", "Web Search", billingbreakdown.UnitCalls, float64(summary.ClaudeWebSearchCallCount), summary.ClaudeWebSearchPrice, 1000))
		surcharge = surcharge.Add(decimal.NewFromFloat(summary.ClaudeWebSearchPrice).
			Div(decimal.NewFromInt(1000)).
			Mul(dGroupRatio).
			Mul(dQuotaPerUnit).
			Mul(decimal.NewFromInt(int64(summary.ClaudeWebSearchCallCount))))
	}

	if relayInfo.ResponsesUsageInfo != nil {
		if fileSearchTool, exists := relayInfo.ResponsesUsageInfo.BuiltInTools[dto.BuildInToolFileSearch]; exists && fileSearchTool.CallCount > 0 {
			summary.FileSearchCallCount = fileSearchTool.CallCount
			summary.FileSearchPrice = operation_setting.GetToolPrice("file_search")
			summary.ToolCallItems = append(summary.ToolCallItems, billingbreakdown.CountItem("file_search", "File Search", billingbreakdown.UnitCalls, float64(fileSearchTool.CallCount), summary.FileSearchPrice, 1000))
			surcharge = surcharge.Add(decimal.NewFromFloat(summary.FileSearchPrice).
				Mul(decimal.NewFromInt(int64(fileSearchTool.CallCount))).
				Div(decimal.NewFromInt(1000)).
				Mul(dGroupRatio).
				Mul(dQuotaPerUnit))
		}
	}

	if ctx.GetBool("image_generation_call") {
		summary.ImageGenerationCallPrice = operation_setting.GetGPTImage1PriceOnceCall(ctx.GetString("image_generation_call_quality"), ctx.GetString("image_generation_call_size"))
		summary.ToolCallItems = append(summary.ToolCallItems, billingbreakdown.CountItem("image_generation", "Image Generation", billingbreakdown.UnitCalls, 1, summary.ImageGenerationCallPrice, 1))
		surcharge = surcharge.Add(decimal.NewFromFloat(summary.ImageGenerationCallPrice).
			Mul(dGroupRatio).
			Mul(dQuotaPerUnit))
	}

	return surcharge
}

func composeTieredTextQuota(relayInfo *relaycommon.RelayInfo, summary textQuotaSummary, tieredQuota int, tieredResult *billingexpr.TieredResult) int {
	if summary.ToolCallSurchargeQuota.IsZero() {
		return tieredQuota
	}

	if tieredResult != nil {
		if snap := relayInfo.TieredBillingSnapshot; snap != nil {
			return saturateQuotaDecimal(decimal.NewFromFloat(tieredResult.ActualQuotaBeforeGroup).
				Mul(decimal.NewFromFloat(snap.GroupRatio)).
				Add(summary.ToolCallSurchargeQuota).
				Round(0))
		}
	}

	// eflow: saturate the final sum (not just the surcharge) to the int32 quota
	// bound — persisted quota columns are 32-bit, and tieredQuota can already be
	// near the ceiling so adding the surcharge could overflow.
	return saturateQuotaDecimal(decimal.NewFromInt(int64(tieredQuota)).Add(summary.ToolCallSurchargeQuota.Round(0)))
}

// Compare before narrowing: Decimal.IntPart itself can overflow int64.
func saturateQuotaDecimal(v decimal.Decimal) int {
	if v.GreaterThan(decimal.NewFromInt(math.MaxInt32)) {
		return math.MaxInt32
	}
	if v.LessThan(decimal.NewFromInt(math.MinInt32)) {
		return math.MinInt32
	}
	return int(v.IntPart())
}

func calculateTextQuotaSummary(ctx *gin.Context, relayInfo *relaycommon.RelayInfo, usage *dto.Usage) textQuotaSummary {
	summary := textQuotaSummary{
		ModelName:            relayInfo.OriginModelName,
		TokenName:            ctx.GetString("token_name"),
		UseTimeSeconds:       time.Now().Unix() - relayInfo.StartTime.Unix(),
		CompletionRatio:      relayInfo.PriceData.CompletionRatio,
		CacheRatio:           relayInfo.PriceData.CacheRatio,
		ImageRatio:           relayInfo.PriceData.ImageRatio,
		ModelRatio:           relayInfo.PriceData.ModelRatio,
		GroupRatio:           relayInfo.PriceData.GroupRatioInfo.GroupRatio,
		ModelPrice:           relayInfo.PriceData.ModelPrice,
		QuotaPerUnit:         common.GetQuotaPerUnit(),
		CacheCreationRatio:   relayInfo.PriceData.CacheCreationRatio,
		CacheCreationRatio5m: relayInfo.PriceData.CacheCreation5mRatio,
		CacheCreationRatio1h: relayInfo.PriceData.CacheCreation1hRatio,
		UsageSemantic:        usageSemanticFromUsage(relayInfo, usage),
	}
	summary.IsClaudeUsageSemantic = summary.UsageSemantic == "anthropic"

	if usage == nil {
		// When a stream ends abnormally (client disconnect, upstream timeout, etc.)
		// before any completion tokens are produced, do not charge prompt tokens.
		// The user received no output; billing with estimated prompt tokens is
		// incorrect. The zero-TotalTokens guard below will set Quota=0.
		// For non-stream requests (or normally-ended streams) with missing usage,
		// fall back to estimated prompt tokens as before.
		if relayInfo.IsStream && !relayInfo.StreamStatus.IsNormalEnd() && !relayInfo.ClientReceivedOutput(ctx) {
			usage = &dto.Usage{}
		} else {
			usage = &dto.Usage{
				PromptTokens:     relayInfo.GetEstimatePromptTokens(),
				CompletionTokens: 0,
				TotalTokens:      relayInfo.GetEstimatePromptTokens(),
			}
		}
	}

	summary.PromptTokens = usage.PromptTokens
	summary.CompletionTokens = usage.CompletionTokens
	summary.TotalTokens = usage.PromptTokens + usage.CompletionTokens
	summary.CacheTokens = usage.PromptTokensDetails.CachedTokens
	summary.CacheCreationTokens = usage.PromptTokensDetails.CacheCreationTokensTotal()
	summary.CacheCreationTokens5m = usage.ClaudeCacheCreation5mTokens
	summary.CacheCreationTokens1h = usage.ClaudeCacheCreation1hTokens
	summary.ImageInputTokens = usage.PromptTokensDetails.ImageTokens
	summary.ImageOutputTokens = usage.CompletionTokenDetails.ImageTokens
	summary.AudioTokens = usage.PromptTokensDetails.AudioTokens
	legacyClaudeDerived := isLegacyClaudeDerivedOpenAIUsage(relayInfo, usage)
	if !summary.IsClaudeUsageSemantic && !legacyClaudeDerived {
		summary.CacheCreationTokens12h = usage.PromptTokensDetails.CacheWrite12hTokens()
	}
	isOpenRouterClaudeBilling := relayInfo.ChannelMeta != nil &&
		relayInfo.ChannelType == constant.ChannelTypeOpenRouter &&
		summary.IsClaudeUsageSemantic

	if isOpenRouterClaudeBilling {
		summary.PromptTokens -= summary.CacheTokens
		isUsingCustomSettings := relayInfo.PriceData.UsePrice || hasCustomModelRatio(summary.ModelName, relayInfo.PriceData.ModelRatio)
		if summary.CacheCreationTokens == 0 && relayInfo.PriceData.CacheCreationRatio != 1 && usage.Cost != 0 && !isUsingCustomSettings {
			maybeCacheCreationTokens := calcOpenRouterCacheCreateTokens(*usage, relayInfo.PriceData, summary.QuotaPerUnit)
			if maybeCacheCreationTokens >= 0 && summary.PromptTokens >= maybeCacheCreationTokens {
				summary.CacheCreationTokens = maybeCacheCreationTokens
			}
		}
		summary.PromptTokens -= summary.CacheCreationTokens
	}
	summary.QuotaDataTokens = normalizedTextTotalTokens(
		summary,
		summary.IsClaudeUsageSemantic || legacyClaudeDerived,
	)

	dPromptTokens := decimal.NewFromInt(int64(summary.PromptTokens))
	dCacheTokens := decimal.NewFromInt(int64(summary.CacheTokens))
	dImageInputTokens := decimal.NewFromInt(int64(summary.ImageInputTokens))
	dAudioTokens := decimal.NewFromInt(int64(summary.AudioTokens))
	dCompletionTokens := decimal.NewFromInt(int64(summary.CompletionTokens))
	dCachedCreationTokens := decimal.NewFromInt(int64(summary.CacheCreationTokens))
	dCompletionRatio := decimal.NewFromFloat(summary.CompletionRatio)
	dCacheRatio := decimal.NewFromFloat(summary.CacheRatio)
	dImageRatio := decimal.NewFromFloat(summary.ImageRatio)
	dModelRatio := decimal.NewFromFloat(summary.ModelRatio)
	dGroupRatio := decimal.NewFromFloat(summary.GroupRatio)
	dModelPrice := decimal.NewFromFloat(summary.ModelPrice)
	dCacheCreationRatio := decimal.NewFromFloat(summary.CacheCreationRatio)
	dCacheCreationRatio5m := decimal.NewFromFloat(summary.CacheCreationRatio5m)
	dCacheCreationRatio1h := decimal.NewFromFloat(summary.CacheCreationRatio1h)
	dQuotaPerUnit := decimal.NewFromFloat(summary.QuotaPerUnit)

	ratio := dModelRatio.Mul(dGroupRatio)
	summary.ToolCallSurchargeQuota = calculateTextToolCallSurcharge(ctx, relayInfo, &summary)

	var audioInputQuota decimal.Decimal
	// eflow: 计费明细与下面的扣费计算用同一批数值逐项填写。
	breakdown := &billingbreakdown.Breakdown{
		GroupRatio:     summary.GroupRatio,
		UserGroupRatio: relayInfo.PriceData.GroupRatioInfo.HasSpecialRatio,
		Extras:         append([]billingbreakdown.Item(nil), summary.ToolCallItems...),
		Post:           otherRatioFactors(relayInfo.PriceData.OtherRatios, "Price parameter: "),
	}
	quotaPerUnitFloat := summary.QuotaPerUnit
	if !relayInfo.PriceData.UsePrice {
		breakdown.Mode = billingbreakdown.ModeRatio
		breakdown.ModelRatio = summary.ModelRatio
		ratioItem := func(key, label string, tokens decimal.Decimal, subRatio float64) billingbreakdown.Item {
			return billingbreakdown.RatioTokenItem(key, label, tokens.InexactFloat64(), summary.ModelRatio, subRatio, quotaPerUnitFloat)
		}
		var promptDeductions []billingbreakdown.TokenDeduction
		var cacheItems []billingbreakdown.Item
		baseTokens := dPromptTokens

		var cachedTokensWithRatio decimal.Decimal
		if !dCacheTokens.IsZero() {
			if !summary.IsClaudeUsageSemantic && !legacyClaudeDerived {
				baseTokens = baseTokens.Sub(dCacheTokens)
				promptDeductions = append(promptDeductions, billingbreakdown.TokenDeduction{VarName: "cr", Tokens: dCacheTokens.InexactFloat64()})
			}
			cachedTokensWithRatio = dCacheTokens.Mul(dCacheRatio)
			cacheItems = append(cacheItems, ratioItem("cr", "Cache Read", dCacheTokens, summary.CacheRatio))
		}

		var cachedCreationTokensWithRatio decimal.Decimal
		hasSplitCacheCreationTokens := summary.CacheCreationTokens5m > 0 || summary.CacheCreationTokens1h > 0
		if !dCachedCreationTokens.IsZero() || hasSplitCacheCreationTokens {
			if !summary.IsClaudeUsageSemantic && !legacyClaudeDerived {
				baseTokens = baseTokens.Sub(dCachedCreationTokens)
				cachedCreationTokensWithRatio = dCachedCreationTokens.Mul(dCacheCreationRatio)
				if !dCachedCreationTokens.IsZero() {
					promptDeductions = append(promptDeductions, billingbreakdown.TokenDeduction{VarName: "cc", Tokens: dCachedCreationTokens.InexactFloat64()})
					cacheItems = append(cacheItems, ratioItem("cc", "Cache Write", dCachedCreationTokens, summary.CacheCreationRatio))
				}
			} else {
				remaining := max(summary.CacheCreationTokens-summary.CacheCreationTokens5m-summary.CacheCreationTokens1h, 0)
				cachedCreationTokensWithRatio = decimal.NewFromInt(int64(remaining)).Mul(dCacheCreationRatio)
				cachedCreationTokensWithRatio = cachedCreationTokensWithRatio.Add(decimal.NewFromInt(int64(summary.CacheCreationTokens5m)).Mul(dCacheCreationRatio5m))
				cachedCreationTokensWithRatio = cachedCreationTokensWithRatio.Add(decimal.NewFromInt(int64(summary.CacheCreationTokens1h)).Mul(dCacheCreationRatio1h))
				if remaining > 0 {
					cacheItems = append(cacheItems, ratioItem("cc", "Cache Write", decimal.NewFromInt(int64(remaining)), summary.CacheCreationRatio))
				}
				if summary.CacheCreationTokens5m > 0 {
					cacheItems = append(cacheItems, ratioItem("cc5m", "Cache Write (5m)", decimal.NewFromInt(int64(summary.CacheCreationTokens5m)), summary.CacheCreationRatio5m))
				}
				if summary.CacheCreationTokens1h > 0 {
					cacheItems = append(cacheItems, ratioItem("cc1h", "Cache Write (1h)", decimal.NewFromInt(int64(summary.CacheCreationTokens1h)), summary.CacheCreationRatio1h))
				}
			}
		}

		var imageTokensWithRatio decimal.Decimal
		var imageItem *billingbreakdown.Item
		if !dImageInputTokens.IsZero() {
			baseTokens = baseTokens.Sub(dImageInputTokens)
			imageTokensWithRatio = dImageInputTokens.Mul(dImageRatio)
			promptDeductions = append(promptDeductions, billingbreakdown.TokenDeduction{VarName: "img", Tokens: dImageInputTokens.InexactFloat64()})
			item := ratioItem("img", "Image In", dImageInputTokens, summary.ImageRatio)
			imageItem = &item
		}

		if !dAudioTokens.IsZero() {
			summary.AudioInputPrice = operation_setting.GetGeminiInputAudioPricePerMillionTokens(summary.ModelName)
			if summary.AudioInputPrice > 0 {
				baseTokens = baseTokens.Sub(dAudioTokens)
				audioInputQuota = decimal.NewFromFloat(summary.AudioInputPrice).
					Div(decimal.NewFromInt(1000000)).Mul(dAudioTokens).Mul(dGroupRatio).Mul(dQuotaPerUnit)
				promptDeductions = append(promptDeductions, billingbreakdown.TokenDeduction{VarName: "ai", Tokens: dAudioTokens.InexactFloat64()})
				breakdown.Extras = append(breakdown.Extras, billingbreakdown.TokenItem("ai", "Audio Input Price", dAudioTokens.InexactFloat64(), summary.AudioInputPrice))
			}
		}

		// OpenAI cache-write usage reports unadjusted prefix counts, so
		// cached_tokens + cache_write_tokens can exceed prompt_tokens and the
		// remainder can go negative. Clamp at zero so overlap never turns into
		// a negative base charge.
		if baseTokens.IsNegative() {
			baseTokens = decimal.Zero
		}
		if len(promptDeductions) > 0 {
			breakdown.Normalizations = []billingbreakdown.TokenNormalization{{VarName: "p", RawTokens: float64(summary.PromptTokens), Deductions: promptDeductions, NormalizedTokens: baseTokens.InexactFloat64()}}
		}
		breakdown.Items = append(breakdown.Items,
			ratioItem("p", "Input", baseTokens, 1),
			ratioItem("c", "Output", dCompletionTokens, summary.CompletionRatio))
		breakdown.Items = append(breakdown.Items, cacheItems...)
		if imageItem != nil {
			breakdown.Items = append(breakdown.Items, *imageItem)
		}

		promptQuota := baseTokens.Add(cachedTokensWithRatio).Add(imageTokensWithRatio).Add(cachedCreationTokensWithRatio)
		completionQuota := dCompletionTokens.Mul(dCompletionRatio)
		quotaCalculateDecimal := promptQuota.Add(completionQuota).Mul(ratio)
		quotaCalculateDecimal = quotaCalculateDecimal.Add(summary.ToolCallSurchargeQuota)
		quotaCalculateDecimal = quotaCalculateDecimal.Add(audioInputQuota)

		if len(relayInfo.PriceData.OtherRatios) > 0 {
			for _, otherRatio := range relayInfo.PriceData.OtherRatios {
				quotaCalculateDecimal = quotaCalculateDecimal.Mul(decimal.NewFromFloat(otherRatio))
			}
		}

		if !ratio.IsZero() && quotaCalculateDecimal.LessThanOrEqual(decimal.Zero) {
			quotaCalculateDecimal = decimal.NewFromInt(1)
			breakdown.Adjust = billingbreakdown.AdjustMinOne
		}
		summary.Quota = common.QuotaFromDecimal(quotaCalculateDecimal)
	} else {
		breakdown.Mode = billingbreakdown.ModePerCall
		breakdown.ModelPrice = summary.ModelPrice
		breakdown.Items = []billingbreakdown.Item{billingbreakdown.CountItem("per_call", "Per-call", billingbreakdown.UnitCalls, 1, summary.ModelPrice, 1)}
		quotaCalculateDecimal := dModelPrice.Mul(dQuotaPerUnit).Mul(dGroupRatio)
		quotaCalculateDecimal = quotaCalculateDecimal.Add(summary.ToolCallSurchargeQuota)
		quotaCalculateDecimal = quotaCalculateDecimal.Add(audioInputQuota)
		if len(relayInfo.PriceData.OtherRatios) > 0 {
			for _, otherRatio := range relayInfo.PriceData.OtherRatios {
				quotaCalculateDecimal = quotaCalculateDecimal.Mul(decimal.NewFromFloat(otherRatio))
			}
		}
		summary.Quota = common.QuotaFromDecimal(quotaCalculateDecimal)
	}

	if !summary.hasBillableUsage() || (relayInfo.ImageSettlement != nil && relayInfo.ImageSettlement.Billed == 0) {
		summary.Quota = 0
		breakdown.Adjust = billingbreakdown.AdjustNoUsage
	} else if !ratio.IsZero() && summary.Quota == 0 {
		summary.Quota = 1
		breakdown.Adjust = billingbreakdown.AdjustMinOne
	}
	summary.Breakdown = breakdown.Finish(summary.Quota, quotaPerUnitFloat)

	return summary
}

func usageSemanticFromUsage(relayInfo *relaycommon.RelayInfo, usage *dto.Usage) string {
	if usage != nil && usage.UsageSemantic != "" {
		return usage.UsageSemantic
	}
	if relayInfo != nil && relayInfo.GetFinalRequestRelayFormat() == types.RelayFormatClaude {
		return "anthropic"
	}
	return "openai"
}

// classifyBillingAnomaly 判定本次消费日志的计费异常类别（constant.BillingAnomaly*）。
// 结算为 0 一律视为上游无用量（免单，仅审核）；否则优先采用渠道处理器的显式标注，
// 未标注时：处理器没给 usage（按预估 prompt 结算）或走了本地计数，都视为输入被估算。
func classifyBillingAnomaly(ctx *gin.Context, relayInfo *relaycommon.RelayInfo, originUsage *dto.Usage, totalTokens int) int {
	if totalTokens == 0 {
		return constant.BillingAnomalyNoUpstreamUsage
	}
	if v, ok := common.GetContextKey(ctx, constant.ContextKeyBillingAnomaly); ok {
		if anomaly, ok := v.(int); ok {
			return anomaly
		}
	}
	// 语音按时长/字符本地计数是常规计费口径，不算异常。
	switch relayInfo.RelayMode {
	case relayconstant.RelayModeAudioSpeech, relayconstant.RelayModeAudioTranscription, relayconstant.RelayModeAudioTranslation:
		return constant.BillingAnomalyNone
	}
	if originUsage == nil || common.GetContextKeyBool(ctx, constant.ContextKeyLocalCountTokens) {
		return constant.BillingAnomalyInputEstimated
	}
	return constant.BillingAnomalyNone
}

// extraContent 是调用方附加的日志正文（如图片尺寸），每段同时带中文原文和结构化消息，
// 见 model.LogContentPart。
func PostTextConsumeQuota(ctx *gin.Context, relayInfo *relaycommon.RelayInfo, usage *dto.Usage, extraContent []model.LogContentPart) {
	originUsage := usage
	if usage == nil {
		extraContent = append(extraContent, model.LogPart("上游无计费信息", "Upstream returned no usage"))
	}
	if originUsage != nil {
		ObserveChannelAffinityUsageCacheByRelayFormat(ctx, usage, relayInfo.GetFinalRequestRelayFormat())
	}
	// eflow: bill a corrected 5m/1h cache-write split (both pricing paths and
	// the log read the same usage); the reported values go to the log audit.
	usage, cacheCreationAdjusted := normalizeCacheCreationUsage(relayInfo, usage)

	adminRejectReason := common.GetContextKeyString(ctx, constant.ContextKeyAdminRejectReason)
	summary := calculateTextQuotaSummary(ctx, relayInfo, usage)

	var tieredResult *billingexpr.TieredResult
	tieredBillingApplied := false
	// Zero reported usage is logged as "cannot charge" below; tiered constants
	// must not bill it either, matching the ratio path.
	if originUsage != nil && summary.hasBillableUsage() {
		var tieredUsedVars map[string]bool
		if snap := relayInfo.TieredBillingSnapshot; snap != nil {
			tieredUsedVars = billingexpr.UsedVars(snap.ExprString)
		}
		tieredParams, tieredNormalizations := BuildTieredTokenParamsWithNormalization(usage, summary.IsClaudeUsageSemantic, tieredUsedVars)
		tieredOk, tieredQuota, tieredRes := TryTieredSettle(relayInfo, tieredParams)
		if tieredOk {
			tieredBillingApplied = true
			summary.ImageCacheTokens = int(tieredParams.ImgCR)
			tieredResult = tieredRes
			summary.Quota = composeTieredTextQuota(relayInfo, summary, tieredQuota, tieredRes)
			// eflow: 表达式结算的计费明细；结算失败按预扣收取时没有逐项数据。
			if b := tieredBreakdown(relayInfo.TieredBillingSnapshot, summary.ModelName, tieredParams, tieredNormalizations, tieredRes, summary.ToolCallItems, time.Now().Unix()); b != nil {
				summary.Breakdown = b.Finish(summary.Quota, summary.QuotaPerUnit)
			} else {
				summary.Breakdown = unitemizedBreakdown(relayInfo.TieredBillingSnapshot.BillingMode, "Charged amount", summary.Quota, summary.GroupRatio)
			}
		}
	}

	toolCallPart := func(name string, count int, cost string) model.LogContentPart {
		return model.LogPart(fmt.Sprintf("%s 调用 %d 次，调用花费 %s", name, count, cost),
			"{{name}} called {{count}} times, cost {{quota}}", map[string]any{"name": name, "count": count, "quota": cost})
	}
	if summary.WebSearchCallCount > 0 {
		extraContent = append(extraContent, toolCallPart("Web Search", summary.WebSearchCallCount, decimal.NewFromFloat(summary.WebSearchPrice).Mul(decimal.NewFromInt(int64(summary.WebSearchCallCount))).Div(decimal.NewFromInt(1000)).Mul(decimal.NewFromFloat(summary.GroupRatio)).Mul(decimal.NewFromFloat(summary.QuotaPerUnit)).String()))
	}
	if summary.ClaudeWebSearchCallCount > 0 {
		extraContent = append(extraContent, toolCallPart("Claude Web Search", summary.ClaudeWebSearchCallCount, decimal.NewFromFloat(summary.ClaudeWebSearchPrice).Div(decimal.NewFromInt(1000)).Mul(decimal.NewFromFloat(summary.GroupRatio)).Mul(decimal.NewFromFloat(summary.QuotaPerUnit)).Mul(decimal.NewFromInt(int64(summary.ClaudeWebSearchCallCount))).String()))
	}
	if summary.FileSearchCallCount > 0 {
		extraContent = append(extraContent, toolCallPart("File Search", summary.FileSearchCallCount, decimal.NewFromFloat(summary.FileSearchPrice).Mul(decimal.NewFromInt(int64(summary.FileSearchCallCount))).Div(decimal.NewFromInt(1000)).Mul(decimal.NewFromFloat(summary.GroupRatio)).Mul(decimal.NewFromFloat(summary.QuotaPerUnit)).String()))
	}
	if summary.AudioInputPrice > 0 && summary.AudioTokens > 0 {
		cost := decimal.NewFromFloat(summary.AudioInputPrice).Div(decimal.NewFromInt(1000000)).Mul(decimal.NewFromInt(int64(summary.AudioTokens))).Mul(decimal.NewFromFloat(summary.GroupRatio)).Mul(decimal.NewFromFloat(summary.QuotaPerUnit)).String()
		extraContent = append(extraContent, model.LogPart(fmt.Sprintf("Audio Input 花费 %s", cost), "Audio input cost {{quota}}", map[string]any{"quota": cost}))
	}
	if summary.ImageGenerationCallPrice > 0 {
		cost := decimal.NewFromFloat(summary.ImageGenerationCallPrice).Mul(decimal.NewFromFloat(summary.GroupRatio)).Mul(decimal.NewFromFloat(summary.QuotaPerUnit)).String()
		extraContent = append(extraContent, model.LogPart(fmt.Sprintf("Image Generation Call 花费 %s", cost), "Image generation call cost {{quota}}", map[string]any{"quota": cost}))
	}

	billable := summary.hasBillableUsage()
	settlement := settleUsage(ctx, relayInfo, summary.Quota, billable)
	if settlement.Failed {
		extraContent = append(extraContent, settlement.logPart())
	}
	if !billable && settlement.Charged == 0 {
		extraContent = append(extraContent, model.LogPart("上游没有返回计费信息，无法扣费（可能是上游超时）", "Upstream returned no usage, so nothing was charged (possibly an upstream timeout)"))
		logger.LogError(ctx, fmt.Sprintf("total tokens is 0, cannot consume quota, userId %d, channelId %d, tokenId %d, model %s， pre-consumed quota %d", relayInfo.UserId, relayInfo.ChannelId, relayInfo.TokenId, summary.ModelName, relayInfo.FinalPreConsumedQuota))
	}

	logModel := summary.ModelName
	if strings.HasPrefix(logModel, "gpt-4-gizmo") {
		logModel = "gpt-4-gizmo-*"
		extraContent = append(extraContent, model.LogPart(fmt.Sprintf("模型 %s", summary.ModelName), "Model {{model}}", map[string]any{"model": summary.ModelName}))
	}
	if strings.HasPrefix(logModel, "gpt-4o-gizmo") {
		logModel = "gpt-4o-gizmo-*"
		extraContent = append(extraContent, model.LogPart(fmt.Sprintf("模型 %s", summary.ModelName), "Model {{model}}", map[string]any{"model": summary.ModelName}))
	}

	logContent, logParts := model.JoinLogContent(extraContent, ", ")
	var other map[string]any
	if summary.IsClaudeUsageSemantic {
		other = GenerateClaudeOtherInfo(ctx, relayInfo,
			summary.ModelRatio, summary.GroupRatio, summary.CompletionRatio,
			summary.CacheTokens, summary.CacheRatio,
			summary.CacheCreationTokens, summary.CacheCreationRatio,
			summary.CacheCreationTokens5m, summary.CacheCreationRatio5m,
			summary.CacheCreationTokens1h, summary.CacheCreationRatio1h,
			summary.ModelPrice, relayInfo.PriceData.GroupRatioInfo.GroupSpecialRatio)
		other["usage_semantic"] = "anthropic"
	} else {
		other = GenerateTextOtherInfo(ctx, relayInfo, summary.ModelRatio, summary.GroupRatio, summary.CompletionRatio, summary.CacheTokens, summary.CacheRatio, summary.ModelPrice, relayInfo.PriceData.GroupRatioInfo.GroupSpecialRatio)
	}
	if images := relayInfo.ImageSettlement; images != nil {
		other["image_requested_count"] = images.Requested
		other["image_returned_count"] = images.Returned
		other["image_billed_count"] = images.Billed
	}
	if adminRejectReason != "" {
		other["reject_reason"] = adminRejectReason
	}
	if cacheCreationAdjusted != nil {
		other["cache_creation_adjusted"] = cacheCreationAdjusted
	}
	if summary.ImageInputTokens != 0 || summary.ImageOutputTokens != 0 {
		other["image"] = true
		// Always write both sides when image details exist. The explicit zero
		// distinguishes new logs from legacy logs where image_output actually
		// contained input image tokens.
		other["image_input"] = summary.ImageInputTokens
		other["image_output"] = summary.ImageOutputTokens
		if summary.ImageInputTokens != 0 {
			other["image_ratio"] = summary.ImageRatio
		}
	}
	if summary.WebSearchCallCount > 0 {
		other["web_search"] = true
		other["web_search_call_count"] = summary.WebSearchCallCount
		other["web_search_price"] = summary.WebSearchPrice
	} else if summary.ClaudeWebSearchCallCount > 0 {
		other["web_search"] = true
		other["web_search_call_count"] = summary.ClaudeWebSearchCallCount
		other["web_search_price"] = summary.ClaudeWebSearchPrice
	}
	if summary.FileSearchCallCount > 0 {
		other["file_search"] = true
		other["file_search_call_count"] = summary.FileSearchCallCount
		other["file_search_price"] = summary.FileSearchPrice
	}
	if summary.AudioInputPrice > 0 && summary.AudioTokens > 0 {
		other["audio_input_seperate_price"] = true
		other["audio_input_token_count"] = summary.AudioTokens
		other["audio_input_price"] = summary.AudioInputPrice
	}
	if summary.ImageGenerationCallPrice > 0 {
		other["image_generation_call"] = true
		other["image_generation_call_price"] = summary.ImageGenerationCallPrice
	}
	if summary.CacheCreationTokens > 0 {
		other["cache_creation_tokens"] = summary.CacheCreationTokens
		other["cache_creation_ratio"] = summary.CacheCreationRatio
	}
	if summary.CacheCreationTokens5m > 0 {
		other["cache_creation_tokens_5m"] = summary.CacheCreationTokens5m
		other["cache_creation_ratio_5m"] = summary.CacheCreationRatio5m
	}
	if summary.CacheCreationTokens1h > 0 {
		other["cache_creation_tokens_1h"] = summary.CacheCreationTokens1h
		other["cache_creation_ratio_1h"] = summary.CacheCreationRatio1h
	}
	if summary.CacheCreationTokens12h > 0 {
		other["cache_creation_tokens_12h"] = summary.CacheCreationTokens12h
	}
	if summary.ImageCacheTokens > 0 {
		other["image_cache_tokens"] = summary.ImageCacheTokens
	}
	cacheWriteTokens := cacheWriteTokensTotal(summary)
	if cacheWriteTokens > 0 {
		// cache_write_tokens: normalized cache creation total for UI display.
		// If split 5m/1h values are present, this is their sum; otherwise it falls back
		// to cache_creation_tokens.
		other["cache_write_tokens"] = cacheWriteTokens
	}
	if relayInfo.GetFinalRequestRelayFormat() != types.RelayFormatClaude && usage != nil && usage.UsageSource != "" && usage.InputTokens > 0 {
		// input_tokens_total: explicit normalized total input used by the usage log UI.
		// Only write this field when upstream/current conversion has already provided a
		// reliable total input value and tagged the usage source. Do not infer it from
		// prompt/cache fields here, otherwise old upstream payloads may be double-counted.
		other["input_tokens_total"] = usage.InputTokens
	}
	if tieredBillingApplied {
		InjectTieredBillingInfo(other, relayInfo, tieredResult)
	}
	if source := ctx.GetString("knowledge_usage_source"); source != "" {
		other["knowledge_usage_source"] = source
		other["knowledge_image_usage_known"] = ctx.GetBool("knowledge_image_usage_known")
	}
	billingAnomaly := classifyBillingAnomaly(ctx, relayInfo, originUsage, summary.billableTokens())
	settlement.attachAdminInfo(other)
	summary.Breakdown = settlement.breakdown(summary.Breakdown, summary.GroupRatio)
	applyBreakdownContext(ctx, relayInfo, summary.Breakdown, billingAnomaly)
	billingbreakdown.Attach(other, summary.Breakdown)

	model.RecordConsumeLog(ctx, relayInfo.UserId, model.RecordConsumeLogParams{
		ChannelId:        relayInfo.ChannelId,
		PromptTokens:     summary.PromptTokens,
		CompletionTokens: summary.CompletionTokens,
		QuotaDataTokens:  summary.QuotaDataTokens,
		ModelName:        logModel,
		TokenName:        summary.TokenName,
		Quota:            settlement.Charged,
		Content:          logContent,
		ContentParts:     logParts,
		TokenId:          relayInfo.TokenId,
		UseTimeSeconds:   int(summary.UseTimeSeconds),
		IsStream:         relayInfo.IsStream,
		Group:            relayInfo.UsingGroup,
		Other:            other,
		BillingAnomaly:   billingAnomaly,
	})
	gopool.Go(func() {
		perfmetrics.RecordRelaySample(relayInfo, true, int64(summary.CompletionTokens))
	})
}
