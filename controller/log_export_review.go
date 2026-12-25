package controller

// eflow: 使用明细每行的复核信息：缓存 / 图片 / 音频用量、计费方式与单价、计费过程文本、
// 按公式复算金额与复核说明、会话指纹。
//
// 只从日志 other 里读白名单字段：用量 token、本站售价与倍率、billing_breakdown、
// admin_info.channel_affinity 的 key_fp（以及换算来源通俗名称用的来源类型）。渠道、上游模型名、
// 上游价格、admin_info 其余内容一律不读不写，用户自助导出与管理员导出输出完全相同。

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"

	"eflow.local/new-api/common"
	"eflow.local/new-api/constant"
	"eflow.local/new-api/model"
	"eflow.local/new-api/pkg/billingbreakdown"
)

// logReview 是一条日志的复核列。数值列为空串表示没有这项数据。
type logReview struct {
	cacheRead, cache5m, cache1h, cache12h, cacheOther string
	imageIn, imageOut, audioIn, audioOut, webSearch   string
	cacheReadTokens, cacheWriteTokens                 int64

	mode, tier                               string
	modelRatio, perCallPrice, groupRatio     string
	groupRatioKind, priceDetail              string
	process, recomputed, diff, notes, source string
	sessionFP, sessionSource                 string
	consistent, reviewable                   bool
	priceKeyMode                             string
}

func tokenCell(v float64) string {
	if v <= 0 || math.IsNaN(v) || math.IsInf(v, 0) {
		return ""
	}
	return billingbreakdown.FormatNumber(v)
}

func yuanCell(v float64) string {
	return strconv.FormatFloat(v, 'f', 6, 64)
}

// itemPriceText 渲染一个计费项的单价，例如「输入 2.5元/百万tokens」。
func itemPriceText(it billingbreakdown.Item) string {
	label := billingbreakdown.LabelZh(it.Label)
	switch {
	case it.Unit == billingbreakdown.UnitQuota:
		return label + " " + billingbreakdown.FormatNumber(it.Amount) + "元"
	case it.Unit == billingbreakdown.UnitTokens && it.Per == 1_000_000:
		return label + " " + billingbreakdown.FormatNumber(it.Price) + "元/百万tokens"
	case it.Per == 1000:
		return label + " " + billingbreakdown.FormatNumber(it.Price) + "元/千次"
	case it.Unit == billingbreakdown.UnitSeconds:
		return label + " " + billingbreakdown.FormatNumber(it.Price) + "元/秒"
	}
	return label + " " + billingbreakdown.FormatNumber(it.Price) + "元/次"
}

func breakdownPriceDetail(b *billingbreakdown.Breakdown) string {
	var parts []string
	for _, it := range b.Items {
		parts = append(parts, itemPriceText(it))
	}
	for _, it := range b.Extras {
		parts = append(parts, itemPriceText(it))
	}
	for _, m := range b.Multipliers {
		parts = append(parts, billingbreakdown.LabelZh(m.Label)+" "+billingbreakdown.FormatNumber(m.Value))
	}
	for _, p := range b.Post {
		parts = append(parts, billingbreakdown.LabelZh(p.Label)+" "+billingbreakdown.FormatNumber(p.Value))
	}
	return strings.Join(parts, "；")
}

// hasRecordedGroupRatio 判断旧日志是否记下了分组倍率（或有效的用户专属倍率）。
func hasRecordedGroupRatio(o billingbreakdown.Other) bool {
	if user, ok := o.Number("user_group_ratio"); ok && user != -1 {
		return true
	}
	_, ok := o.Number("group_ratio")
	return ok
}

// legacyBreakdown 为没有 billing_breakdown 的旧日志在读取时重建同一种结构的计费明细
// （Source = reconstructed，不回写日志）：加和类计费用前端同款 BuildLegacyFormula；
// 按秒（音频）、按次、任务结算差额、退款按日志字段另行重建。只用日志 other 里当时存下的倍率、
// 价格与 token 数，不读当前的价格配置。missing 非空表示缺少的字段：b 为 nil 时无法重建，
// b 不为 nil 时计费项能列出但合计算不出来（如缺分组倍率），调用方不给复算金额。
func legacyBreakdown(l *model.Log, o billingbreakdown.Other, qpu float64) (b *billingbreakdown.Breakdown, missing string) {
	if l.Type == model.LogTypeRefund {
		return billingbreakdown.FromLegacyBreakdown(billingbreakdown.NewRefund(l.Quota, qpu)), ""
	}
	if o == nil {
		return nil, "计费字段"
	}
	legacyLog := billingbreakdown.LegacyLog{ModelName: l.ModelName, PromptTokens: l.PromptTokens, CompletionTokens: l.CompletionTokens, CreatedAt: l.CreatedAt}
	if pre, ok := o.Number("pre_consumed_quota"); ok {
		if actual, ok2 := o.Number("actual_quota"); ok2 {
			group, _ := o.Number("group_ratio")
			return billingbreakdown.FromLegacyBreakdown(billingbreakdown.NewTaskSettle(int(pre), int(actual), l.Quota, group, qpu)), ""
		}
	}
	groupMissing := ""
	if !hasRecordedGroupRatio(o) {
		groupMissing = "分组倍率"
	}
	mode := o.String("billing_mode")
	if mode == "audio_seconds" {
		// 按秒计费的语音识别：秒数记在 Tokens 列，按倍率公式计费。
		if _, ok := o.Number("model_ratio"); !ok {
			return nil, "模型倍率"
		}
		ratioOnly := billingbreakdown.Other{}
		for k, v := range o {
			if k != "billing_mode" {
				ratioOnly[k] = v
			}
		}
		if b := billingbreakdown.FromLegacy(billingbreakdown.BuildLegacyFormula(legacyLog, ratioOnly), ratioOnly, l.Quota, qpu); b != nil {
			b.Mode = billingbreakdown.ModeAudioSeconds
			return b, groupMissing
		}
		return nil, "可计价的用量"
	}
	if b := billingbreakdown.FromLegacy(billingbreakdown.BuildLegacyFormula(legacyLog, o), o, l.Quota, qpu); b != nil {
		return b, groupMissing
	}
	if mode == "tiered_expr" || mode == "flat_price" {
		if o.String("expr_b64") == "" {
			return nil, "计费表达式"
		}
		return nil, "匹配档位的单价（表达式里找不到记录的档位）"
	}
	price, ok := o.Number("model_price")
	if !ok || price <= 0 {
		if _, hasRatio := o.Number("model_ratio"); !hasRatio {
			return nil, "模型倍率或按次价格"
		}
		return nil, "可计价的用量"
	}
	if groupMissing != "" {
		return nil, groupMissing
	}
	b = &billingbreakdown.Breakdown{Mode: billingbreakdown.ModePerCall, ModelPrice: price}
	if o.True("is_task") {
		b.Mode = billingbreakdown.ModeTask
	}
	b.Items = []billingbreakdown.Item{billingbreakdown.CountItem("per_call", "Per-call", billingbreakdown.UnitCalls, 1, price, 1)}
	if user, ok := o.Number("user_group_ratio"); ok && user != -1 {
		b.GroupRatio, b.UserGroupRatio = user, true
	} else {
		b.GroupRatio, _ = o.Number("group_ratio")
	}
	if secs, ok := o.Number("dur_sec"); ok && secs > 0 {
		b.Mode = billingbreakdown.ModeDurationSeconds
		b.Items = []billingbreakdown.Item{billingbreakdown.CountItem("seconds", "Billed per second", billingbreakdown.UnitSeconds, secs, price, 1)}
	}
	b.Finish(l.Quota, qpu)
	return billingbreakdown.FromLegacyBreakdown(b), ""
}

func sessionFromOther(o billingbreakdown.Other, b *billingbreakdown.Breakdown) (fp, source string) {
	if b != nil && b.Session != nil {
		return b.Session.Fingerprint, billingbreakdown.SessionSourceZh(b.Session.Source)
	}
	aff := o.Object("admin_info").Object("channel_affinity")
	if aff == nil {
		return "", ""
	}
	fp = aff.String("key_fp")
	if fp == "" {
		return "", ""
	}
	return fp, billingbreakdown.SessionSourceZh(billingbreakdown.SessionSourceCode(aff.String("key_source"), aff.String("key_key"), aff.String("key_path")))
}

var billingAnomalyNotes = map[int]string{
	constant.BillingAnomalyInputEstimated:  billingbreakdown.FlagZh(billingbreakdown.FlagInputEstimated),
	constant.BillingAnomalyOutputEstimated: billingbreakdown.FlagZh(billingbreakdown.FlagOutputEstimated),
	constant.BillingAnomalyNoUpstreamUsage: billingbreakdown.FlagZh(billingbreakdown.FlagNoUpstreamUsage),
}

// reviewLog 算出一条日志的复核列。
func reviewLog(l *model.Log) logReview {
	r := logReview{}
	qpu := common.GetQuotaPerUnit()
	var o billingbreakdown.Other
	if l.Other != "" {
		_ = json.Unmarshal([]byte(l.Other), &o)
	}

	if o != nil {
		r.cacheRead = tokenCell(o.OrZero("cache_tokens"))
		c5, c1, c12 := o.OrZero("cache_creation_tokens_5m"), o.OrZero("cache_creation_tokens_1h"), o.OrZero("cache_creation_tokens_12h")
		r.cache5m, r.cache1h, r.cache12h = tokenCell(c5), tokenCell(c1), tokenCell(c12)
		total := o.OrZero("cache_creation_tokens")
		r.cacheOther = tokenCell(math.Max(total-c5-c1-c12, 0))
		r.cacheReadTokens = int64(o.OrZero("cache_tokens"))
		r.cacheWriteTokens = int64(math.Max(total, c5+c1))
		in, out := billingbreakdown.ImageTokens(o)
		r.imageIn, r.imageOut = tokenCell(in), tokenCell(out)
		r.audioIn, r.audioOut = tokenCell(o.OrZero("audio_input")), tokenCell(o.OrZero("audio_output"))
		r.webSearch = tokenCell(o.OrZero("web_search_call_count"))
	}

	var notes []string
	var b *billingbreakdown.Breakdown
	missing := ""
	if l.Type == model.LogTypeConsume || l.Type == model.LogTypeRefund {
		b = billingbreakdown.FromOther(o)
	}
	switch {
	case b != nil:
		r.source = "结算记录"
	case l.Type == model.LogTypeConsume || l.Type == model.LogTypeRefund:
		// 旧日志不回写，读取时统一转换成同一种结构，之后与新日志走同一套展示。
		b, missing = legacyBreakdown(l, o, qpu)
		if b != nil {
			r.source = "旧日志重建"
			notes = append(notes, "旧日志按当时记录重建")
			if b.Mode == billingbreakdown.ModeAudioSeconds {
				notes = append(notes, "按秒计费，Tokens 即秒数")
			}
		} else {
			r.source = "无"
		}
		if missing != "" {
			notes = append(notes, "旧日志缺少"+missing+"，无法复算")
		}
	default:
		notes = append(notes, "非消费记录，不涉及计费")
	}
	r.sessionFP, r.sessionSource = sessionFromOther(o, b)

	if b != nil {
		r.mode = billingbreakdown.ModeZh(b.Mode)
		r.priceKeyMode = b.Mode
		r.tier = b.Tier
		if b.ModelRatio > 0 {
			r.modelRatio = billingbreakdown.FormatNumber(b.ModelRatio)
		}
		if b.ModelPrice > 0 {
			r.perCallPrice = billingbreakdown.FormatNumber(b.ModelPrice)
		}
		if missing == "" {
			r.groupRatio = billingbreakdown.FormatNumber(b.GroupRatio)
			r.groupRatioKind = "分组倍率"
			if b.UserGroupRatio {
				r.groupRatioKind = "用户专属倍率"
			}
			if b.GroupIncluded {
				r.groupRatioKind += "（已含在金额内）"
			}
		}
		r.priceDetail = breakdownPriceDetail(b)
		r.process = b.TextZh()
		for _, f := range b.Flags {
			notes = append(notes, billingbreakdown.FlagZh(f))
		}
		switch b.Adjust {
		case billingbreakdown.AdjustMinOne:
			notes = append(notes, "不足最低收费，按 1 额度收取")
		case billingbreakdown.AdjustNoUsage:
			notes = append(notes, "上游未返回用量，本次不扣费")
		case billingbreakdown.AdjustClamped:
			notes = append(notes, "超出额度上限，按上限收取")
		}
		if missing == "" {
			// 字段齐全才给复算金额；缺字段时只列计费项，不猜。
			r.recomputed = yuanCell(b.Total)
			r.reviewable = true
			r.consistent = b.Consistent(l.Quota)
			if b.Adjust == "" && qpu > 0 {
				r.diff = yuanCell(float64(b.RecomputedQuota()-l.Quota) / qpu)
			}
			if !r.consistent {
				reason := "按公式复算与实际扣费不一致"
				if b.Source == billingbreakdown.SourceReconstructed {
					reason += "：旧日志可能有未记录的附加费用（联网搜索、参数倍率等）"
				}
				notes = append(notes, reason)
			}
		} else {
			r.process = ""
		}
	}
	if b == nil || b.Source != billingbreakdown.SourceRecorded {
		if text, ok := billingAnomalyNotes[l.BillingAnomaly]; ok {
			notes = append(notes, text)
		}
		if o.True(common.LogOtherStreamInterruptedAfterOutput) {
			notes = append(notes, billingbreakdown.FlagZh(billingbreakdown.FlagStreamInterruptedOutput))
		}
	}
	if l.UsageRefund != nil && l.UsageRefund.Quota > 0 && qpu > 0 {
		notes = append(notes, "已返还 "+yuanCell(float64(l.UsageRefund.Quota)/qpu)+" 元")
	}
	r.notes = strings.Join(notes, "；")
	return r
}
