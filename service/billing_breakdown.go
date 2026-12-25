package service

// eflow: 结算时写进日志 other.billing_breakdown 的计费明细（见 pkg/billingbreakdown）。
// 明细在各结算路径算出扣费额度的同一处，用同一批数值填写，不另行推算；
// 只写本站售价、倍率、用户用量与会话指纹，不写任何上游信息。

import (
	"math"
	"time"

	"eflow.local/new-api/common"
	"eflow.local/new-api/constant"
	"eflow.local/new-api/pkg/billingbreakdown"
	"eflow.local/new-api/pkg/billingexpr"
	relaycommon "eflow.local/new-api/relay/common"

	"github.com/gin-gonic/gin"
)

// otherRatioFactors 把计价参数倍率（PriceData.OtherRatios）按 key 排序成乘数。
// 计费代码对每个参数倍率都相乘，这里只省略恰好为 1 的（乘 1 不改变结果）。
func otherRatioFactors(ratios map[string]float64, labelPrefix string) []billingbreakdown.Factor {
	if len(ratios) == 0 {
		return nil
	}
	all := make(map[string]float64, len(ratios))
	for k, v := range ratios {
		if v != 1 {
			all[k] = v
		}
	}
	factors := billingbreakdown.SortedFactors(all, labelPrefix)
	// SortedFactors 会跳过 <= 0 的值；计费代码照乘，所以补回来保证合计一致。
	for k, v := range all {
		if v <= 0 || math.IsNaN(v) || math.IsInf(v, 0) {
			factors = append(factors, billingbreakdown.Factor{Key: k, Label: labelPrefix + k, Value: v})
		}
	}
	return factors
}

// channelAffinitySession 取本次请求渠道亲和的会话指纹（会话值 SHA1 前 8 位）与来源的通俗名称。
// 亲和规则名、分组、取值路径、key_hint 等站点路由配置一律不写。
func channelAffinitySession(c *gin.Context) *billingbreakdown.Session {
	if c == nil {
		return nil
	}
	anyInfo, ok := c.Get(ginKeyChannelAffinityLogInfo)
	if !ok || anyInfo == nil {
		return nil
	}
	info, ok := anyInfo.(map[string]any)
	if !ok {
		return nil
	}
	fp, _ := info["key_fp"].(string)
	if fp == "" {
		return nil
	}
	source, _ := info["key_source"].(string)
	key, _ := info["key_key"].(string)
	path, _ := info["key_path"].(string)
	return &billingbreakdown.Session{Fingerprint: fp, Source: billingbreakdown.SessionSourceCode(source, key, path)}
}

// applyBreakdownContext 补上会话指纹、估算 / 异常标记与流式中断标记。
func applyBreakdownContext(c *gin.Context, relayInfo *relaycommon.RelayInfo, b *billingbreakdown.Breakdown, anomaly int) {
	if b == nil {
		return
	}
	b.Session = channelAffinitySession(c)
	switch anomaly {
	case constant.BillingAnomalyInputEstimated:
		b.AddFlag(billingbreakdown.FlagInputEstimated)
	case constant.BillingAnomalyOutputEstimated:
		b.AddFlag(billingbreakdown.FlagOutputEstimated)
	case constant.BillingAnomalyNoUpstreamUsage:
		b.AddFlag(billingbreakdown.FlagNoUpstreamUsage)
	}
	if c != nil && relayInfo != nil && relayInfo.StreamInterruptedAfterOutput(c) {
		b.AddFlag(billingbreakdown.FlagStreamInterruptedOutput)
	}
}

// settledAudioBreakdown 选出音频 / 实时会话最终采用的计费明细：表达式结算成功时用表达式明细，
// 否则用倍率明细；用量为 0 不扣费时标为无用量。
func settledAudioBreakdown(c *gin.Context, relayInfo *relaycommon.RelayInfo, ratioBreakdown *billingbreakdown.Breakdown, tieredOk bool, tieredRes *billingexpr.TieredResult, params billingexpr.TokenParams, normalizations []billingbreakdown.TokenNormalization, modelName string, quota int, noUsage bool) *billingbreakdown.Breakdown {
	qpu := common.GetQuotaPerUnit()
	b := ratioBreakdown
	if tieredOk {
		b = tieredBreakdown(relayInfo.TieredBillingSnapshot, modelName, params, normalizations, tieredRes, nil, time.Now().Unix())
		if b == nil {
			b = unitemizedBreakdown(relayInfo.TieredBillingSnapshot.BillingMode, "Charged amount", quota, relayInfo.PriceData.GroupRatioInfo.GroupRatio)
		}
	}
	if b == nil {
		return nil
	}
	b.UserGroupRatio = relayInfo.PriceData.GroupRatioInfo.HasSpecialRatio
	if noUsage {
		b.Adjust = billingbreakdown.AdjustNoUsage
	}
	b.Finish(quota, qpu)
	anomaly := constant.BillingAnomalyNone
	if noUsage {
		anomaly = constant.BillingAnomalyNoUpstreamUsage
	}
	applyBreakdownContext(c, relayInfo, b, anomaly)
	return b
}

// perCallBreakdown 是按次价格的明细：单价 × 分组倍率 × 参数倍率。和实际扣费对不上时
// （例如价格规则还有别的维度）改记为没有逐项明细的实际扣费，不硬凑。
func perCallBreakdown(mode string, modelPrice, groupRatio float64, userGroupRatio bool, ratios map[string]float64, ratioLabel string, quota int) *billingbreakdown.Breakdown {
	qpu := common.GetQuotaPerUnit()
	b := &billingbreakdown.Breakdown{
		Mode:           mode,
		ModelPrice:     modelPrice,
		Items:          []billingbreakdown.Item{billingbreakdown.CountItem("per_call", "Per-call", billingbreakdown.UnitCalls, 1, modelPrice, 1)},
		GroupRatio:     groupRatio,
		UserGroupRatio: userGroupRatio,
		Post:           otherRatioFactors(ratios, ratioLabel),
	}
	b.Finish(quota, qpu)
	if !b.Consistent(quota) {
		return unitemizedBreakdown(mode, "Task charge", quota, groupRatio)
	}
	return b
}

// taskSubmitBreakdown 是异步任务提交时的明细。任务插件路径直接用算额度时的基础额度
// （价格规则结果，已含分组倍率）与参数倍率；其它任务按「按次单价 × 分组倍率 × 参数倍率」核对。
func taskSubmitBreakdown(info *relaycommon.RelayInfo, quota int) *billingbreakdown.Breakdown {
	if info == nil {
		return nil
	}
	price := info.PriceData
	qpu := common.GetQuotaPerUnit()
	group := price.GroupRatioInfo.GroupRatio
	if price.TaskBaseQuotaSet && qpu > 0 {
		b := &billingbreakdown.Breakdown{
			Mode:           billingbreakdown.ModeTask,
			Items:          []billingbreakdown.Item{billingbreakdown.QuotaItem("task_base", "Task base charge", float64(price.TaskBaseQuota)/qpu)},
			GroupRatio:     group,
			UserGroupRatio: price.GroupRatioInfo.HasSpecialRatio,
			GroupIncluded:  true,
			Post:           otherRatioFactors(price.TaskQuotaRatios, "Task parameter: "),
		}
		if price.UsePrice {
			b.ModelPrice = price.ModelPrice
		} else if price.ModelRatio > 0 {
			b.ModelRatio = price.ModelRatio
		}
		b.Finish(quota, qpu)
		if b.Consistent(quota) {
			return b
		}
		return unitemizedBreakdown(billingbreakdown.ModeTask, "Task charge", quota, group)
	}
	if price.UsePrice || price.ModelPrice > 0 {
		return perCallBreakdown(billingbreakdown.ModeTask, price.ModelPrice, group, price.GroupRatioInfo.HasSpecialRatio, price.OtherRatios, "Task parameter: ", quota)
	}
	return unitemizedBreakdown(billingbreakdown.ModeTask, "Task charge", quota, group)
}

// unitemizedBreakdown 用于计费代码没有逐项数据的情况（如表达式结算失败按预扣收取）：
// 只记录实际扣费金额，并标注没有逐项明细。
func unitemizedBreakdown(mode, label string, quota int, groupRatio float64) *billingbreakdown.Breakdown {
	return billingbreakdown.NewUnitemized(mode, label, quota, groupRatio, common.GetQuotaPerUnit())
}

// tieredBreakdown 按表达式结算的结果写明细：计费项取匹配档位里的 `变量 * 单价` 与本次实际计价数量，
// 档位外的请求规则 / 分时倍率 = 表达式输出 ÷ 档位金额（两者都来自这次结算）。档位不是简单
// 线性加和时只记录档位金额。extras 是表达式之外另加的工具调用费用（已在计费代码里乘分组倍率）。
func tieredBreakdown(snap *billingexpr.BillingSnapshot, modelName string, params billingexpr.TokenParams, normalizations []billingbreakdown.TokenNormalization, res *billingexpr.TieredResult, extras []billingbreakdown.Item, createdAt int64) *billingbreakdown.Breakdown {
	if snap == nil || res == nil {
		return nil
	}
	version, _ := billingexpr.ParseExprVersion(snap.ExprString)
	exprAmount := billingexpr.ExpressionAmount(res.ExprOutput, version)
	b := &billingbreakdown.Breakdown{
		Mode:       snap.BillingMode,
		Tier:       res.MatchedTier,
		GroupRatio: snap.GroupRatio,
		Extras:     extras,
	}
	qty := map[string]float64{
		"p": params.P, "c": params.C, "cr": params.CR, "cc": params.CC, "cc1h": params.CC1h, "cc12h": params.CC12h,
		"img": params.Img, "img_cr": params.ImgCR, "img_o": params.ImgO, "ai": params.AI, "ao": params.AO,
	}
	terms, ok := billingexpr.MatchedTierTerms(snap.ExprString, res.MatchedTier)
	tierAmount := 0.0
	if ok {
		used := map[string]bool{}
		for k, v := range terms.Coefficients {
			if v > 0 {
				used[k] = true
			}
		}
		sum := 0.0
		for _, key := range billingbreakdown.PricingVarKeys() {
			coef := terms.Coefficients[key]
			if coef <= 0 || qty[key] <= 0 {
				continue
			}
			item := billingbreakdown.TokenItem(key, billingbreakdown.ExprItemLabel(key, used, modelName), qty[key], coef*terms.AmountScale*1_000_000)
			b.Items = append(b.Items, item)
			sum += item.Amount
		}
		tierAmount = res.TierCost * terms.AmountScale
		if math.Abs(sum-tierAmount) > 1e-9*math.Max(1, math.Abs(tierAmount)) {
			ok = false
		} else {
			b.Normalizations = normalizations
		}
	}
	if !ok || tierAmount <= 0 {
		b.Items = []billingbreakdown.Item{billingbreakdown.QuotaItem("expr", "Billing expression", exprAmount)}
		b.Normalizations = nil
	} else if ratio := exprAmount / tierAmount; math.Abs(ratio-1) > 1e-12 {
		label := "Request rule multiplier"
		key := "rule"
		if tm, has := billingbreakdown.TimeMultiplierAt(snap.ExprString, createdAt); has && math.Abs(tm-ratio) <= 1e-9*math.Max(1, ratio) {
			label, key = "Time-based pricing", "time"
		}
		b.Multipliers = []billingbreakdown.Factor{{Key: key, Label: label, Value: ratio}}
	}
	return b
}
