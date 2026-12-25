package service

import (
	"encoding/base64"
	"net/http"
	"strings"

	"eflow.local/new-api/common"
	"eflow.local/new-api/constant"
	"eflow.local/new-api/dto"
	"eflow.local/new-api/pkg/billingbreakdown"
	"eflow.local/new-api/pkg/billingexpr"
	relaycommon "eflow.local/new-api/relay/common"
	"eflow.local/new-api/setting/billing_setting"
	"eflow.local/new-api/types"

	"github.com/gin-gonic/gin"
)

func appendRequestPath(ctx *gin.Context, relayInfo *relaycommon.RelayInfo, other map[string]any) {
	if other == nil {
		return
	}
	if ctx != nil && ctx.Request != nil && ctx.Request.URL != nil {
		if path := ctx.Request.URL.Path; path != "" {
			other["request_path"] = path
			return
		}
	}
	if relayInfo != nil && relayInfo.RequestURLPath != "" {
		path := relayInfo.RequestURLPath
		if idx := strings.Index(path, "?"); idx != -1 {
			path = path[:idx]
		}
		other["request_path"] = path
	}
}

func GenerateTextOtherInfo(ctx *gin.Context, relayInfo *relaycommon.RelayInfo, modelRatio, groupRatio, completionRatio float64,
	cacheTokens int, cacheRatio float64, modelPrice float64, userGroupRatio float64) map[string]any {
	other := make(map[string]any)
	other["model_ratio"] = modelRatio
	other["group_ratio"] = groupRatio
	other["completion_ratio"] = completionRatio
	other["cache_tokens"] = cacheTokens
	other["cache_ratio"] = cacheRatio
	other["model_price"] = modelPrice
	other["user_group_ratio"] = userGroupRatio
	other["frt"] = float64(relayInfo.FirstResponseTime.UnixMilli() - relayInfo.StartTime.UnixMilli())
	if relayInfo.ReasoningEffort != "" {
		other["reasoning_effort"] = relayInfo.ReasoningEffort
	}
	if relayInfo.IsModelMapped {
		other["is_model_mapped"] = true
		other["upstream_model_name"] = relayInfo.UpstreamModelName
	}

	isSystemPromptOverwritten := common.GetContextKeyBool(ctx, constant.ContextKeySystemPromptOverride)
	if isSystemPromptOverwritten {
		other["is_system_prompt_overwritten"] = true
	}

	adminInfo := make(map[string]any)
	adminInfo["use_channel"] = ctx.GetStringSlice("use_channel")
	if attempts := protocolAttemptsForLog(ctx, relayInfo); len(attempts) > 0 {
		adminInfo["protocol_attempts"] = attempts
	}
	isMultiKey := common.GetContextKeyBool(ctx, constant.ContextKeyChannelIsMultiKey)
	if isMultiKey {
		adminInfo["is_multi_key"] = true
		adminInfo["multi_key_index"] = common.GetContextKeyInt(ctx, constant.ContextKeyChannelMultiKeyIndex)
	}

	isLocalCountTokens := common.GetContextKeyBool(ctx, constant.ContextKeyLocalCountTokens)
	if isLocalCountTokens {
		adminInfo["local_count_tokens"] = isLocalCountTokens
	}

	AppendChannelAffinityAdminInfo(ctx, adminInfo)
	// eflow: 思考参数冲突按上游口径（8a11b4305）消解而非报错时留个标记（上游走转换诊断，eflow 没有那套），
	// 只给管理员看。
	if len(relayInfo.ReasoningAdjustments) > 0 {
		adminInfo["reasoning_adjustments"] = relayInfo.ReasoningAdjustments
	}

	// eflow: 上游报告与本地统计的搜索次数对比，只给管理员看，不参与扣费。
	if counts := relayInfo.SearchCountsForLog(); counts != nil {
		adminInfo["search_counts"] = counts
	}

	other["admin_info"] = adminInfo
	AppendResponseModelLogInfo(relayInfo, other)
	appendRequestPath(ctx, relayInfo, other)
	appendRequestConversionChain(relayInfo, other)
	appendFinalRequestFormat(relayInfo, other)
	appendParamOverrideInfo(relayInfo, other)
	appendStreamStatus(relayInfo, other)
	// eflow: 已送达内容后中途中断、按已交付部分结算的流，单独打标；分组监控据此计数
	// （仍按成功算可用率），用量日志也能直接筛出。
	if relayInfo.StreamInterruptedAfterOutput(ctx) {
		other[common.LogOtherStreamInterruptedAfterOutput] = true
	}
	AppendRiskAuditToOther(other, relayInfo.RiskAudit)
	// eflow: 按音频秒数计费的模型（阿里 ASR，billing_mode=audio_seconds），
	// 把标记写进日志，前端用量日志据此把"详情/Tokens"按秒渲染。计费秒数
	// 即 prompt_tokens（adapter 把秒数当 token），无需另记。tiered_expr 由
	// InjectTieredBillingInfo 单独写，与此互不冲突。
	if relayInfo != nil {
		if bm := billing_setting.GetBillingMode(relayInfo.OriginModelName); bm == billing_setting.BillingModeAudioSeconds {
			other["billing_mode"] = bm
		}
	}
	return other
}

// protocolAttemptsForLog returns the earlier attempts plus the one that is
// producing this consume log. The relay records an attempt only after it
// returns, which is after its consume log was written.
func protocolAttemptsForLog(ctx *gin.Context, relayInfo *relaycommon.RelayInfo) []map[string]any {
	attempts, _ := common.GetContextKeyType[[]map[string]any](ctx, constant.ContextKeyProtocolAttempts)
	if relayInfo == nil || relayInfo.ChannelMeta == nil || relayInfo.ProtocolAttemptMode == "" {
		return attempts
	}
	current := map[string]any{"channel_id": relayInfo.ChannelId, "mode": relayInfo.ProtocolAttemptMode, "status": http.StatusOK}
	return append(append(make([]map[string]any, 0, len(attempts)+1), attempts...), current)
}

// AppendResponseModelLogInfo 把上游声明的响应模型写进日志 other.response_model（诊断用）。
// 只存三个名字，是否不一致由读取方按名称现算（见 relay/common/response_model.go）。
// 请求、上游、响应三者一致且没有模型映射时不写，避免冗余。
func AppendResponseModelLogInfo(relayInfo *relaycommon.RelayInfo, other map[string]any) {
	if relayInfo == nil || relayInfo.ResponseModel == nil || other == nil {
		return
	}
	observation := relayInfo.ResponseModel
	if observation.ReturnedModel == observation.RequestedModel &&
		(observation.UpstreamModel == "" || observation.UpstreamModel == observation.RequestedModel) &&
		(relayInfo.ChannelMeta == nil || !relayInfo.IsModelMapped) {
		return
	}
	other["response_model"] = *observation
}

func appendParamOverrideInfo(relayInfo *relaycommon.RelayInfo, other map[string]any) {
	if relayInfo == nil || other == nil || len(relayInfo.ParamOverrideAudit) == 0 {
		return
	}
	other["po"] = relayInfo.ParamOverrideAudit
}

func appendStreamStatus(relayInfo *relaycommon.RelayInfo, other map[string]any) {
	if relayInfo == nil || other == nil || !relayInfo.IsStream || relayInfo.StreamStatus == nil {
		return
	}
	ss := relayInfo.StreamStatus
	status := "ok"
	if !ss.IsNormalEnd() || ss.HasErrors() {
		status = "error"
	}
	streamInfo := map[string]any{
		"status":     status,
		"end_reason": string(ss.EndReason),
	}
	if terminal, ok := ss.TerminalSnapshot(); ok {
		streamInfo["message_stop_received"] = terminal.Response == relaycommon.ResponseOutcomeCompleted
		if terminal.Response != relaycommon.ResponseOutcomeUnknown {
			streamInfo["response_status"] = string(terminal.Response)
		}
		if terminal.StopReason != "" {
			streamInfo["stop_reason"] = terminal.StopReason
		}
		if terminal.LastEvent != "" {
			streamInfo["last_event"] = terminal.LastEvent
		}
		if !terminal.LastOutput.IsZero() {
			streamInfo["last_output_at_ms"] = terminal.LastOutput.UnixMilli()
		}
		// 只标注静默 EOF。明确错误、客户端取消、兼容上游的 [DONE] 仍按原有路径处理。
		streamInfo["suspected_truncation"] = terminal.Response == relaycommon.ResponseOutcomeUnknown &&
			ss.EndReason == relaycommon.StreamEndReasonEOF && !ss.ResponseFailed()
	}
	if ss.EndError != nil {
		streamInfo["end_error"] = common.PublicErrorText(ss.EndError.Error())
	}
	if ss.ErrorCount > 0 {
		streamInfo["error_count"] = ss.ErrorCount
		messages := make([]string, 0, len(ss.Errors))
		for _, e := range ss.Errors {
			messages = append(messages, common.PublicErrorText(e.Message))
		}
		streamInfo["errors"] = messages
	}
	other["stream_status"] = streamInfo
}

func appendRequestConversionChain(relayInfo *relaycommon.RelayInfo, other map[string]any) {
	if relayInfo == nil || other == nil {
		return
	}
	if len(relayInfo.RequestConversionChain) == 0 {
		return
	}
	chain := make([]string, 0, len(relayInfo.RequestConversionChain))
	for _, f := range relayInfo.RequestConversionChain {
		switch f {
		case types.RelayFormatOpenAI:
			chain = append(chain, "OpenAI Compatible")
		case types.RelayFormatClaude:
			chain = append(chain, "Claude Messages")
		case types.RelayFormatGemini:
			chain = append(chain, "Google Gemini")
		case types.RelayFormatOpenAIResponses:
			chain = append(chain, "OpenAI Responses")
		default:
			chain = append(chain, string(f))
		}
	}
	if len(chain) == 0 {
		return
	}
	other["request_conversion"] = chain
}

func appendFinalRequestFormat(relayInfo *relaycommon.RelayInfo, other map[string]any) {
	if relayInfo == nil || other == nil {
		return
	}
	if relayInfo.GetFinalRequestRelayFormat() == types.RelayFormatClaude {
		// claude indicates the final upstream request format is Claude Messages.
		// Frontend log rendering uses this to keep the original Claude input display.
		other["claude"] = true
	}
}

func GenerateWssOtherInfo(ctx *gin.Context, relayInfo *relaycommon.RelayInfo, usage *dto.RealtimeUsage, modelRatio, groupRatio, completionRatio, audioRatio, audioCompletionRatio, modelPrice, userGroupRatio float64) map[string]any {
	info := GenerateTextOtherInfo(ctx, relayInfo, modelRatio, groupRatio, completionRatio, 0, 0.0, modelPrice, userGroupRatio)
	info["ws"] = true
	info["audio_input"] = usage.InputTokenDetails.AudioTokens
	info["audio_output"] = usage.OutputTokenDetails.AudioTokens
	info["text_input"] = usage.InputTokenDetails.TextTokens
	info["text_output"] = usage.OutputTokenDetails.TextTokens
	info["audio_ratio"] = audioRatio
	info["audio_completion_ratio"] = audioCompletionRatio
	return info
}

func GenerateAudioOtherInfo(ctx *gin.Context, relayInfo *relaycommon.RelayInfo, usage *dto.Usage, modelRatio, groupRatio, completionRatio, audioRatio, audioCompletionRatio, modelPrice, userGroupRatio float64) map[string]any {
	info := GenerateTextOtherInfo(ctx, relayInfo, modelRatio, groupRatio, completionRatio, 0, 0.0, modelPrice, userGroupRatio)
	info["audio"] = true
	info["audio_input"] = usage.PromptTokensDetails.AudioTokens
	info["audio_output"] = usage.CompletionTokenDetails.AudioTokens
	info["text_input"] = usage.PromptTokensDetails.TextTokens
	info["text_output"] = usage.CompletionTokenDetails.TextTokens
	info["audio_ratio"] = audioRatio
	info["audio_completion_ratio"] = audioCompletionRatio
	return info
}

func GenerateClaudeOtherInfo(ctx *gin.Context, relayInfo *relaycommon.RelayInfo, modelRatio, groupRatio, completionRatio float64,
	cacheTokens int, cacheRatio float64,
	cacheCreationTokens int, cacheCreationRatio float64,
	cacheCreationTokens5m int, cacheCreationRatio5m float64,
	cacheCreationTokens1h int, cacheCreationRatio1h float64,
	modelPrice float64, userGroupRatio float64) map[string]any {
	info := GenerateTextOtherInfo(ctx, relayInfo, modelRatio, groupRatio, completionRatio, cacheTokens, cacheRatio, modelPrice, userGroupRatio)
	info["claude"] = true
	info["cache_creation_tokens"] = cacheCreationTokens
	info["cache_creation_ratio"] = cacheCreationRatio
	if cacheCreationTokens5m != 0 {
		info["cache_creation_tokens_5m"] = cacheCreationTokens5m
		info["cache_creation_ratio_5m"] = cacheCreationRatio5m
	}
	if cacheCreationTokens1h != 0 {
		info["cache_creation_tokens_1h"] = cacheCreationTokens1h
		info["cache_creation_ratio_1h"] = cacheCreationRatio1h
	}
	return info
}

func GenerateMjOtherInfo(relayInfo *relaycommon.RelayInfo, priceData types.PriceData) map[string]any {
	other := make(map[string]any)
	other["model_price"] = priceData.ModelPrice
	other["group_ratio"] = priceData.GroupRatioInfo.GroupRatio
	if priceData.GroupRatioInfo.HasSpecialRatio {
		other["user_group_ratio"] = priceData.GroupRatioInfo.GroupSpecialRatio
	}
	appendRequestPath(nil, relayInfo, other)
	// eflow: 计费明细：按次单价 × 分组倍率（与 priceData.Quota 的计算一致时逐项记录）。
	billingbreakdown.Attach(other, perCallBreakdown(billingbreakdown.ModePerCall, priceData.ModelPrice, priceData.GroupRatioInfo.GroupRatio, priceData.GroupRatioInfo.HasSpecialRatio, priceData.OtherRatios, "Price parameter: ", priceData.Quota))
	return other
}

// InjectTieredBillingInfo overlays tiered billing fields onto an existing
// module-specific other map. Call this after GenerateTextOtherInfo /
// GenerateClaudeOtherInfo / etc. when the request used tiered_expr billing.
func InjectTieredBillingInfo(other map[string]any, relayInfo *relaycommon.RelayInfo, result *billingexpr.TieredResult) {
	if relayInfo == nil || other == nil {
		return
	}
	snap := relayInfo.TieredBillingSnapshot
	if snap == nil {
		return
	}
	other["billing_mode"] = snap.BillingMode
	other["expr_b64"] = base64.StdEncoding.EncodeToString([]byte(snap.ExprString))
	if result != nil {
		other["matched_tier"] = result.MatchedTier
	}
}
