package service

import (
	"errors"
	"fmt"
	"net/http"

	"eflow.local/new-api/logger"
	"eflow.local/new-api/model"
	"eflow.local/new-api/pkg/billingbreakdown"
	relaycommon "eflow.local/new-api/relay/common"
	"eflow.local/new-api/types"
	"github.com/gin-gonic/gin"
)

// PreConsumeBilling 创建钱包计费会话并执行预扣费。
// 会话存储在 relayInfo.Billing 上，供后续 Settle / Refund 使用。
func PreConsumeBilling(c *gin.Context, preConsumedQuota int, relayInfo *relaycommon.RelayInfo) *types.NewAPIError {
	return PreConsumeBillingWithFloor(c, preConsumedQuota, preConsumedQuota, relayInfo)
}

// PreConsumeBillingWithFloor is PreConsumeBilling for an amount that carries
// an estimate above what the request needs to be accepted (floorQuota). The
// session reserves preConsumedQuota when wallet and token cover it, otherwise
// what is available, and rejects only below floorQuota.
func PreConsumeBillingWithFloor(c *gin.Context, preConsumedQuota int, floorQuota int, relayInfo *relaycommon.RelayInfo) *types.NewAPIError {
	if relayInfo != nil && relayInfo.QuotaClamp != nil {
		return types.NewErrorWithStatusCode(
			relayInfo.QuotaClamp,
			types.ErrorCodeModelPriceError,
			http.StatusBadRequest,
			types.ErrOptionWithSkipRetry(),
		)
	}
	if preConsumedQuota < 0 {
		return types.NewErrorWithStatusCode(
			fmt.Errorf("pre-consume quota cannot be negative: %d", preConsumedQuota),
			types.ErrorCodeModelPriceError,
			http.StatusBadRequest,
			types.ErrOptionWithSkipRetry(),
		)
	}
	session, apiErr := NewBillingSessionWithFloor(c, relayInfo, preConsumedQuota, floorQuota)
	if apiErr != nil {
		return apiErr
	}
	relayInfo.Billing = session
	return nil
}

// ---------------------------------------------------------------------------
// SettleBilling — 后结算辅助函数
// ---------------------------------------------------------------------------

// SettleBilling 执行计费结算。如果 RelayInfo 上有 BillingSession 则通过 session 结算，
// 否则回退到旧的 PostConsumeQuota 路径（兼容按次计费等场景）。
func SettleBilling(ctx *gin.Context, relayInfo *relaycommon.RelayInfo, actualQuota int) error {
	if relayInfo.Billing != nil {
		preConsumed := relayInfo.Billing.GetPreConsumedQuota()
		delta := actualQuota - preConsumed

		if delta > 0 {
			logger.LogInfo(ctx, fmt.Sprintf("预扣费后补扣费：%s（实际消耗：%s，预扣费：%s）",
				logger.FormatQuota(delta),
				logger.FormatQuota(actualQuota),
				logger.FormatQuota(preConsumed),
			))
		} else if delta < 0 {
			logger.LogInfo(ctx, fmt.Sprintf("预扣费后返还扣费：%s（实际消耗：%s，预扣费：%s）",
				logger.FormatQuota(-delta),
				logger.FormatQuota(actualQuota),
				logger.FormatQuota(preConsumed),
			))
		} else {
			logger.LogInfo(ctx, fmt.Sprintf("预扣费与实际消耗一致，无需调整：%s（按次计费）",
				logger.FormatQuota(actualQuota),
			))
		}

		if err := relayInfo.Billing.Settle(actualQuota); err != nil {
			return err
		}

		if actualQuota != 0 {
			checkAndSendQuotaNotify(relayInfo)
		}
		return nil
	}

	// 回退：无 BillingSession 时使用旧路径
	quotaDelta := actualQuota - relayInfo.FinalPreConsumedQuota
	if quotaDelta != 0 {
		return PostConsumeQuota(relayInfo, quotaDelta, relayInfo.FinalPreConsumedQuota, true)
	}
	return nil
}

// usageSettlement 是一次用量结算的实际结果，消费日志和已用额度统计都按 Charged 记录。
type usageSettlement struct {
	Charged int
	// Failed 为 true 时结算没有成功：Expected 是应扣额度，Reserved 是结算前已预扣的额度。
	Failed        bool
	Expected      int
	Reserved      int
	CommitUnknown bool
}

// settleUsage 结算 quota 并累加已用额度统计（参考上游 ecb04deef）。结算在一个事务里，失败时
// 整体回滚，实际扣掉的只有预扣额度；提交时断线则结果未知，按应扣额度记录并标明待核对。
// 不重试，也不退回预扣。
func settleUsage(ctx *gin.Context, relayInfo *relaycommon.RelayInfo, quota int, billable bool) usageSettlement {
	result := usageSettlement{Charged: quota, Expected: quota}
	if err := SettleBilling(ctx, relayInfo, quota); err != nil {
		result.Failed = true
		result.CommitUnknown = errors.Is(err, model.ErrBillingCommitUnknown)
		result.Reserved = relayInfo.FinalPreConsumedQuota
		if relayInfo.Billing != nil {
			result.Reserved = relayInfo.Billing.GetPreConsumedQuota()
		}
		if !result.CommitUnknown {
			result.Charged = result.Reserved
		}
		logger.LogError(ctx, fmt.Sprintf("error settling billing: userId=%d tokenId=%d expected=%d reserved=%d commit_unknown=%t: %s",
			relayInfo.UserId, relayInfo.TokenId, quota, result.Reserved, result.CommitUnknown, err.Error()))
	}
	if billable || result.Charged > 0 {
		model.UpdateUserUsedQuotaAndRequestCount(relayInfo.UserId, result.Charged)
		model.UpdateChannelUsedQuota(relayInfo.ChannelId, result.Charged)
	}
	return result
}

// logPart 是结算失败时附加的日志正文，用户也能看到，不含内部错误。
func (s usageSettlement) logPart() model.LogContentPart {
	if s.CommitUnknown {
		return model.LogPart("结算失败，扣费结果待核对", "Settlement failed, the charge needs to be verified")
	}
	return model.LogPart("结算失败，仅扣除了预扣额度", "Settlement failed, only the pre-consumed quota was charged")
}

// attachAdminInfo 把失败详情写进 admin_info（只有管理员可见）。
func (s usageSettlement) attachAdminInfo(other map[string]any) {
	if !s.Failed {
		return
	}
	adminInfo, _ := other["admin_info"].(map[string]any)
	if adminInfo == nil {
		adminInfo = make(map[string]any)
		other["admin_info"] = adminInfo
	}
	adminInfo["settlement_failure"] = map[string]any{
		"expected_quota":     s.Expected,
		"pre_consumed_quota": s.Reserved,
		"commit_unknown":     s.CommitUnknown,
	}
}

// breakdown 返回与实际扣费一致的计费明细：实扣与应扣不同时逐项明细不再成立，只记实扣额度。
func (s usageSettlement) breakdown(b *billingbreakdown.Breakdown, groupRatio float64) *billingbreakdown.Breakdown {
	if b == nil || s.Charged == s.Expected {
		return b
	}
	charged := unitemizedBreakdown(b.Mode, "Charged amount", s.Charged, groupRatio)
	charged.UserGroupRatio = b.UserGroupRatio
	charged.Session = b.Session
	for _, flag := range b.Flags {
		charged.AddFlag(flag)
	}
	return charged
}
