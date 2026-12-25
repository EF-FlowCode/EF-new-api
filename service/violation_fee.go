package service

import (
	"fmt"
	"strings"
	"time"

	"eflow.local/new-api/common"
	"eflow.local/new-api/constant"
	"eflow.local/new-api/logger"
	"eflow.local/new-api/model"
	"eflow.local/new-api/pkg/billingbreakdown"
	relaycommon "eflow.local/new-api/relay/common"
	"eflow.local/new-api/setting/model_setting"
	"eflow.local/new-api/types"

	"github.com/shopspring/decimal"

	"github.com/gin-gonic/gin"
)

const (
	ViolationFeeCodePrefix     = "violation_fee."
	CSAMViolationMarker        = "Failed check: SAFETY_CHECK_TYPE"
	ContentViolatesUsageMarker = "Content violates usage guidelines"
)

func IsViolationFeeCode(code types.ErrorCode) bool {
	return strings.HasPrefix(string(code), ViolationFeeCodePrefix)
}

// HasCSAMViolationMarker 仅识别 xAI(Grok) 渠道返回的违规标记。其他渠道即使返回相同
// 文案（如通用的 "Content violates usage guidelines"）也不视为 Grok 违规，不扣违规费。
func HasCSAMViolationMarker(err *types.NewAPIError, channelType int) bool {
	if err == nil || channelType != constant.ChannelTypeXai {
		return false
	}
	msg := err.ToOpenAIError().Message
	for _, text := range []string{err.Error(), msg} {
		if strings.Contains(text, CSAMViolationMarker) || strings.Contains(text, ContentViolatesUsageMarker) {
			return true
		}
	}
	return false
}

func WrapAsViolationFeeGrokCSAM(err *types.NewAPIError) *types.NewAPIError {
	if err == nil {
		return nil
	}
	oai := err.ToOpenAIError()
	oai.Type = string(types.ErrorCodeViolationFeeGrokCSAM)
	oai.Code = string(types.ErrorCodeViolationFeeGrokCSAM)
	return types.WithOpenAIError(oai, err.StatusCode, types.ErrOptionWithSkipRetry())
}

// NormalizeViolationFeeError ensures:
// - if the CSAM marker is present, error.code is set to a stable violation-fee code and skip-retry is enabled.
// - if error.code already has the violation-fee prefix, skip-retry is enabled.
//
// It must be called before retry decision logic.
func NormalizeViolationFeeErrorForRelay(err *types.NewAPIError, relayInfo *relaycommon.RelayInfo) *types.NewAPIError {
	return NormalizeViolationFeeError(err, relayChannelType(relayInfo))
}

func NormalizeViolationFeeError(err *types.NewAPIError, channelType int) *types.NewAPIError {
	if err == nil {
		return nil
	}

	if HasCSAMViolationMarker(err, channelType) {
		return WrapAsViolationFeeGrokCSAM(err)
	}

	if IsViolationFeeCode(err.GetErrorCode()) {
		oai := err.ToOpenAIError()
		return types.WithOpenAIError(oai, err.StatusCode, types.ErrOptionWithSkipRetry())
	}

	return err
}

// shouldChargeViolationFee 只对 xAI(Grok) 渠道扣违规费；其他渠道即使透传了同名
// violation_fee 错误码（例如上游是另一层中转）也不扣。
func shouldChargeViolationFee(err *types.NewAPIError, channelType int) bool {
	if err == nil || channelType != constant.ChannelTypeXai {
		return false
	}
	if err.GetErrorCode() == types.ErrorCodeViolationFeeGrokCSAM {
		return true
	}
	// In case some callers didn't normalize, keep a safety net.
	return HasCSAMViolationMarker(err, channelType)
}

// relayChannelType 返回本次最后一次尝试的渠道类型；未进入渠道（ChannelMeta 为空）时返回 0。
func relayChannelType(relayInfo *relaycommon.RelayInfo) int {
	if relayInfo == nil || relayInfo.ChannelMeta == nil {
		return 0
	}
	return relayInfo.ChannelType
}

func calcViolationFeeQuota(amount, groupRatio float64) int {
	if amount <= 0 {
		return 0
	}
	if groupRatio <= 0 {
		return 0
	}
	quota := common.QuotaFromDecimal(decimal.NewFromFloat(amount).
		Mul(decimal.NewFromFloat(common.GetQuotaPerUnit())).
		Mul(decimal.NewFromFloat(groupRatio)).
		Round(0))
	if quota <= 0 {
		return 0
	}
	return quota
}

// ChargeViolationFeeIfNeeded charges an additional fee after the normal flow finishes (including refund).
// It uses Grok fee settings as the fee policy.
func ChargeViolationFeeIfNeeded(ctx *gin.Context, relayInfo *relaycommon.RelayInfo, apiErr *types.NewAPIError) bool {
	if ctx == nil || relayInfo == nil || apiErr == nil {
		return false
	}
	//if relayInfo.IsPlayground {
	//	return false
	//}
	if !shouldChargeViolationFee(apiErr, relayChannelType(relayInfo)) {
		return false
	}

	settings := model_setting.GetGrokSettings()
	if settings == nil || !settings.ViolationDeductionEnabled {
		return false
	}

	groupRatio := relayInfo.PriceData.GroupRatioInfo.GroupRatio
	feeQuota := calcViolationFeeQuota(settings.ViolationDeductionAmount, groupRatio)
	if feeQuota <= 0 {
		return false
	}

	if err := PostConsumeQuota(relayInfo, feeQuota, 0, true); err != nil {
		logger.LogError(ctx, fmt.Sprintf("failed to charge violation fee: %s", err.Error()))
		return false
	}

	model.UpdateUserUsedQuotaAndRequestCount(relayInfo.UserId, feeQuota)
	model.UpdateChannelUsedQuota(relayInfo.ChannelId, feeQuota)

	useTimeSeconds := time.Now().Unix() - relayInfo.StartTime.Unix()
	tokenName := ctx.GetString("token_name")
	oai := apiErr.ToOpenAIError()

	other := map[string]any{
		"violation_fee":        true,
		"violation_fee_code":   string(types.ErrorCodeViolationFeeGrokCSAM),
		"fee_quota":            feeQuota,
		"base_amount":          settings.ViolationDeductionAmount,
		"group_ratio":          groupRatio,
		"status_code":          apiErr.StatusCode,
		"upstream_error_type":  oai.Type,
		"upstream_error_code":  fmt.Sprintf("%v", oai.Code),
		"violation_fee_marker": CSAMViolationMarker,
	}
	// eflow: 计费明细：违规扣费金额 × 分组倍率（即 calcViolationFeeQuota 的计算）。
	feeBreakdown := &billingbreakdown.Breakdown{
		Mode:           billingbreakdown.ModeViolationFee,
		Items:          []billingbreakdown.Item{billingbreakdown.CountItem("violation_fee", "Violation fee", billingbreakdown.UnitCalls, 1, settings.ViolationDeductionAmount, 1)},
		GroupRatio:     groupRatio,
		UserGroupRatio: relayInfo.PriceData.GroupRatioInfo.HasSpecialRatio,
	}
	billingbreakdown.Attach(other, feeBreakdown.Finish(feeQuota, common.GetQuotaPerUnit()))

	model.RecordConsumeLog(ctx, relayInfo.UserId, model.RecordConsumeLogParams{
		ChannelId:      relayInfo.ChannelId,
		ModelName:      relayInfo.OriginModelName,
		TokenName:      tokenName,
		Quota:          feeQuota,
		Content:        "Violation fee charged",
		ContentParts:   []*common.Message{common.NewMessage("Violation fee charged")},
		TokenId:        relayInfo.TokenId,
		UseTimeSeconds: int(useTimeSeconds),
		IsStream:       relayInfo.IsStream,
		Group:          relayInfo.UsingGroup,
		Other:          other,
	})

	return true
}
