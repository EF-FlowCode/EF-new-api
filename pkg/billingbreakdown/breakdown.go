package billingbreakdown

// eflow: 结算时写进日志 other.billing_breakdown 的计费明细，以及导出 / 日志详情共用的
// 「计费过程」文本。明细由各结算路径在算出扣费额度的同一处直接填写（见 service 包），
// 旧日志没有这个字段时用 BuildLegacyFormula 事后重建。
//
// 这个字段对普通用户可见（不在 admin_info 里），只能写本站对用户的售价与倍率、
// 用户自己的用量和会话指纹；渠道、上游模型名、上游价格或成本、上游地址、
// 亲和规则名、参数覆盖模板等一律不写。

import (
	"encoding/json"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

// OtherKey 是日志 other 里存计费明细的字段名。
const OtherKey = "billing_breakdown"

// Version 是 billing_breakdown 的结构版本。
const Version = 1

// 计费方式。
const (
	ModeRatio           = "ratio"            // 按量（模型倍率）
	ModePerCall         = "per_call"         // 按次（模型价格）
	ModeTieredExpr      = "tiered_expr"      // 表达式 / 阶梯
	ModeFlatPrice       = "flat_price"       // 固定 token 单价表达式
	ModeAudioSeconds    = "audio_seconds"    // 按音频秒数
	ModeDurationSeconds = "duration_seconds" // 按视频时长
	ModeTask            = "task"             // 异步任务提交
	ModeTaskSettle      = "task_settle"      // 异步任务结算差额
	ModeRefund          = "refund"           // 退款 / 返还
	ModeViolationFee    = "violation_fee"    // 违规扣费
	ModeBatchFile       = "batch_file"       // 批量文件
)

// 单位。
const (
	UnitTokens  = "tokens"
	UnitCalls   = "calls"
	UnitSeconds = "seconds"
	UnitQuota   = "quota" // 直接是金额（元），qty 恒为 1
)

// 调整：计算值与实际扣费之间由计费代码做过的处理。
const (
	AdjustMinOne  = "min_one"  // 计算结果不足 1 额度，按最低 1 额度收取
	AdjustNoUsage = "no_usage" // 上游没有返回用量，本次不扣费
	AdjustClamped = "clamped"  // 超出额度上限被截断
)

// 用户可见的估算 / 异常标记。
const (
	FlagInputEstimated          = "input_estimated"
	FlagOutputEstimated         = "output_estimated"
	FlagNoUpstreamUsage         = "no_upstream_usage"
	FlagStreamInterruptedOutput = "stream_interrupted_after_output"
	FlagUnitemized              = "unitemized"
)

// Item 是一个计费项。Amount = Qty × Price / Per，单位为元（站内 1 元 = 1 美元），
// 尚未乘倍率与分组倍率。
type Item struct {
	Key    string  `json:"key"`
	Label  string  `json:"label"` // 前端 i18n 键（英文）；中文见 LabelZh
	Qty    float64 `json:"qty"`
	Unit   string  `json:"unit"`
	Price  float64 `json:"price"`           // 每 Per 个单位的价格（元）
	Per    float64 `json:"per"`             // tokens 为 1000000，联网搜索为 1000，其余为 1
	Ratio  float64 `json:"ratio,omitempty"` // 按量计费时相对模型倍率的子倍率（输出为补全倍率等）
	Amount float64 `json:"amount"`
}

// Factor 是一个乘数（分时 / 请求规则倍率、任务参数倍率等）。
type Factor struct {
	Key   string  `json:"key"`
	Label string  `json:"label"`
	Value float64 `json:"value"`
}

// Session 是会话指纹：渠道亲和取到的会话值的 SHA1 前 8 位，以及取值来源代码（见 SessionSourceCode）。
type Session struct {
	Fingerprint string `json:"fp"`
	Source      string `json:"source,omitempty"`
}

// Breakdown 是一次扣费的计费明细。合计（元）= ((Σ Items × Π Multipliers) + Σ Extras)
// × 分组倍率（GroupIncluded 时不再乘）× Π Post；扣费额度 = 合计 × QuotaPerUnit 取整，
// Adjust 非空时以 Adjust 说明的处理为准。
type Breakdown struct {
	V              int                  `json:"v"`
	Mode           string               `json:"mode"`
	Tier           string               `json:"tier,omitempty"`
	ModelRatio     float64              `json:"model_ratio,omitempty"`
	ModelPrice     float64              `json:"model_price,omitempty"`
	Normalizations []TokenNormalization `json:"normalizations,omitempty"`
	Items          []Item               `json:"items"`
	Subtotal       float64              `json:"subtotal"`
	Multipliers    []Factor             `json:"multipliers,omitempty"`
	Extras         []Item               `json:"extras,omitempty"`
	GroupRatio     float64              `json:"group_ratio"`
	UserGroupRatio bool                 `json:"user_group_ratio,omitempty"` // 分组倍率是用户专属倍率
	GroupIncluded  bool                 `json:"group_included,omitempty"`   // 计费项金额已含分组倍率
	Post           []Factor             `json:"post,omitempty"`
	Total          float64              `json:"total"`
	QuotaPerUnit   float64              `json:"quota_per_unit"`
	Quota          int                  `json:"quota"`
	Adjust         string               `json:"adjust,omitempty"`
	Flags          []string             `json:"flags,omitempty"`
	PreQuota       *int                 `json:"pre_quota,omitempty"`    // 任务结算：预扣额度
	ActualQuota    *int                 `json:"actual_quota,omitempty"` // 任务结算：实际额度
	Session        *Session             `json:"session,omitempty"`

	// Source 只在内存里用（不写进日志）：SourceRecorded = 结算时写入的原始记录，
	// SourceReconstructed = 旧日志读出时按当时记录的倍率、价格与 token 数重建。
	Source string `json:"-"`
}

// 明细来源。旧日志不回写，读取时统一转换成同一种结构。
const (
	SourceRecorded      = "recorded"
	SourceReconstructed = "reconstructed"
)

// TokenItem 建一个按 token 计价的计费项，pricePerMillion 为每百万 token 的价格（元）。
func TokenItem(key, label string, qty, pricePerMillion float64) Item {
	return Item{Key: key, Label: label, Qty: qty, Unit: UnitTokens, Price: pricePerMillion, Per: 1_000_000, Amount: qty * pricePerMillion / 1_000_000}
}

// RatioTokenItem 建一个按量（倍率）计费项：单价 = 模型倍率 × 子倍率 × 1e6 / QuotaPerUnit。
func RatioTokenItem(key, label string, qty, modelRatio, ratio, quotaPerUnit float64) Item {
	price := 0.0
	if quotaPerUnit > 0 {
		price = modelRatio * ratio * 1_000_000 / quotaPerUnit
	}
	it := TokenItem(key, label, qty, price)
	it.Ratio = ratio
	return it
}

// CountItem 建一个按次数计价的计费项：Amount = qty × price / per。
func CountItem(key, label, unit string, qty, price, per float64) Item {
	if per <= 0 {
		per = 1
	}
	return Item{Key: key, Label: label, Qty: qty, Unit: unit, Price: price, Per: per, Amount: qty * price / per}
}

// QuotaItem 建一个直接给出金额的计费项（amount 为元）。
func QuotaItem(key, label string, amount float64) Item {
	return Item{Key: key, Label: label, Qty: 1, Unit: UnitQuota, Price: amount, Per: 1, Amount: amount}
}

// Compute 按定义算出 Subtotal 与 Total（元）。
func (b *Breakdown) Compute() {
	subtotal := 0.0
	for _, it := range b.Items {
		subtotal += it.Amount
	}
	total := subtotal
	for _, m := range b.Multipliers {
		total *= m.Value
	}
	for _, e := range b.Extras {
		total += e.Amount
	}
	if !b.GroupIncluded {
		total *= b.GroupRatio
	}
	for _, p := range b.Post {
		total *= p.Value
	}
	b.Subtotal = subtotal
	b.Total = total
}

// Finish 填版本、额度并计算合计，返回自身便于链式调用。
func (b *Breakdown) Finish(quota int, quotaPerUnit float64) *Breakdown {
	b.V = Version
	b.Quota = quota
	b.QuotaPerUnit = quotaPerUnit
	if b.Items == nil {
		b.Items = []Item{}
	}
	b.Compute()
	return b
}

// AddFlag 追加一个标记（去重）。
func (b *Breakdown) AddFlag(flag string) {
	for _, f := range b.Flags {
		if f == flag {
			return
		}
	}
	b.Flags = append(b.Flags, flag)
}

// RecomputedQuota 是按明细复算出的额度（四舍五入，未考虑 Adjust）。
func (b *Breakdown) RecomputedQuota() int {
	return int(math.Round(b.Total * b.QuotaPerUnit))
}

// Consistent 判断按明细复算的额度与实际扣费 quota 是否一致：允许 1 个额度单位的取整误差；
// 最低收费、无用量免单、截断由 Adjust 说明。
func (b *Breakdown) Consistent(quota int) bool {
	switch b.Adjust {
	case AdjustMinOne:
		return quota == 1
	case AdjustNoUsage:
		return quota == 0
	case AdjustClamped:
		return true
	}
	diff := b.RecomputedQuota() - quota
	return diff >= -1 && diff <= 1
}

// SortedFactors 把 map 形式的倍率按 key 排序成 Factor 列表，跳过 1 和非法值。
func SortedFactors(ratios map[string]float64, labelPrefix string) []Factor {
	keys := make([]string, 0, len(ratios))
	for k := range ratios {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var out []Factor
	for _, k := range keys {
		v := ratios[k]
		if v <= 0 || v == 1 || math.IsNaN(v) || math.IsInf(v, 0) {
			continue
		}
		out = append(out, Factor{Key: k, Label: labelPrefix + k, Value: v})
	}
	return out
}

func quotaAmount(quota int, quotaPerUnit float64) float64 {
	if quotaPerUnit <= 0 {
		return 0
	}
	return float64(quota) / quotaPerUnit
}

// NewUnitemized 用于计费代码没有逐项数据的情况：只记录实际扣费金额（已含分组倍率），并标注没有逐项明细。
func NewUnitemized(mode, label string, quota int, groupRatio, quotaPerUnit float64) *Breakdown {
	b := &Breakdown{
		Mode:          mode,
		Items:         []Item{QuotaItem("charged", label, quotaAmount(quota, quotaPerUnit))},
		GroupRatio:    groupRatio,
		GroupIncluded: true,
	}
	b.AddFlag(FlagUnitemized)
	return b.Finish(quota, quotaPerUnit)
}

// NewTaskSettle 是异步任务结算差额的明细：实际额度 − 预扣额度；补扣记消费，退回记退款，
// logQuota 为这条日志记录的额度（差额的绝对值）。
func NewTaskSettle(preQuota, actualQuota, logQuota int, groupRatio, quotaPerUnit float64) *Breakdown {
	pre, actual := preQuota, actualQuota
	b := &Breakdown{
		Mode:          ModeTaskSettle,
		Items:         []Item{QuotaItem("settle_delta", "Settlement difference", quotaAmount(logQuota, quotaPerUnit))},
		GroupRatio:    groupRatio,
		GroupIncluded: true,
		PreQuota:      &pre,
		ActualQuota:   &actual,
	}
	return b.Finish(logQuota, quotaPerUnit)
}

// NewRefund 是退款 / 返还日志的明细：返还金额就是这条日志记录的额度。
func NewRefund(quota int, quotaPerUnit float64) *Breakdown {
	b := &Breakdown{
		Mode:          ModeRefund,
		Items:         []Item{QuotaItem("refund", "Refunded quota", quotaAmount(quota, quotaPerUnit))},
		GroupRatio:    1,
		GroupIncluded: true,
	}
	return b.Finish(quota, quotaPerUnit)
}

// Attach 把明细写进 other（nil 时不写）。
func Attach(other map[string]any, b *Breakdown) {
	if other == nil || b == nil {
		return
	}
	other[OtherKey] = b
}

// FromOther 从已解码的 other 读出结算记录的明细；没有或版本不认识时返回 nil。
func FromOther(o Other) *Breakdown {
	raw, ok := o[OtherKey]
	if !ok || raw == nil {
		return nil
	}
	data, err := json.Marshal(raw)
	if err != nil {
		return nil
	}
	var b Breakdown
	if err := json.Unmarshal(data, &b); err != nil || b.V != Version {
		return nil
	}
	b.Source = SourceRecorded
	return &b
}

// FromLegacy 把旧日志重建出的 Formula 转成同样的明细结构（Source = reconstructed），
// 便于导出用同一套列和文本。只用日志 other 里当时存下的倍率、价格与 token 数。
func FromLegacy(f *Formula, o Other, quota int, quotaPerUnit float64) *Breakdown {
	if f == nil {
		return nil
	}
	b := &Breakdown{Mode: ModeRatio, Source: SourceReconstructed, Normalizations: f.TokenNormalizations}
	if isExpressionMode(o) {
		b.Mode = o.str("billing_mode")
		b.Tier = o.str("matched_tier")
	} else if mr, ok := o.num("model_ratio"); ok {
		b.ModelRatio = mr
	}
	for _, t := range f.Terms {
		b.Items = append(b.Items, TokenItem(t.VarName, t.VarLabel, t.Tokens, t.PricePerMillionUSD))
	}
	if f.TimeMultiplier != nil {
		b.Multipliers = append(b.Multipliers, Factor{Key: "time", Label: "Time-based pricing", Value: *f.TimeMultiplier})
	}
	b.GroupRatio = 1
	if f.GroupRatio != nil {
		b.GroupRatio = *f.GroupRatio
	}
	b.UserGroupRatio = f.GroupRatioIsUserExclusive
	b.Finish(quota, quotaPerUnit)
	b.V = 0 // 不是结算记录
	return b
}

// FromLegacyBreakdown 把按旧日志字段重建的明细标为旧日志重建（不是结算记录）。
func FromLegacyBreakdown(b *Breakdown) *Breakdown {
	if b == nil {
		return nil
	}
	b.Source = SourceReconstructed
	b.V = 0
	return b
}

// ---------------------------------------------------------------------------
// 中文展示
// ---------------------------------------------------------------------------

var labelZh = map[string]string{
	"Input":                   "输入",
	"Output":                  "输出",
	"Cache Read":              "缓存读取",
	"Cache Write":             "缓存写入",
	"Cache Write (5m)":        "缓存写入(5分钟)",
	"Cache Write (30m)":       "缓存写入(30分钟)",
	"Cache Write (1h)":        "缓存写入(1小时)",
	"Cache Write (12h)":       "缓存写入(12小时)",
	"Cache Write (Claude 1h)": "缓存写入(Claude 1小时)",
	"Cache Write (GPT 12h)":   "缓存写入(GPT 12小时)",
	"Image In":                "图片输入",
	"Image Cache Read":        "图片缓存读取",
	"Image Out":               "图片输出",
	"Audio In":                "音频输入",
	"Audio Out":               "音频输出",
	"Video In":                "视频输入",
	"Web Search":              "联网搜索",
	"File Search":             "文件搜索",
	"Image Generation":        "图片生成",
	"Audio Input Price":       "音频输入(单独计价)",
	"Per-call":                "按次",
	"Billed per second":       "按秒",
	"Billing expression":      "计费表达式",
	"Task base charge":        "任务基础费用",
	"Task charge":             "任务费用",
	"Pre-consumed quota":      "预扣额度",
	"Settlement difference":   "结算差额",
	"Actual quota":            "实际额度",
	"Refunded quota":          "返还额度",
	"Violation fee":           "违规扣费",
	"Batch file reserve":      "批量文件预扣",
	"Charged amount":          "扣费金额",
	"Time-based pricing":      "分时倍率",
	"Request rule multiplier": "请求规则倍率",
	"Group Ratio":             "分组倍率",
	"User Exclusive Ratio":    "用户专属倍率",
}

// varLabelZh 是计费过程里「输入Tokens 调整」用到、但本次没有单独计价项时的变量中文名。
var varLabelZh = map[string]string{
	"cr":     "缓存读取",
	"cc":     "缓存写入",
	"cc1h":   "缓存写入(1小时)",
	"cc12h":  "缓存写入(12小时)",
	"img":    "图片输入",
	"img_cr": "图片缓存读取",
	"img_o":  "图片输出",
	"ai":     "音频输入",
	"ao":     "音频输出",
}

// LabelZh 返回计费项 / 倍率的中文名称，未知的按原样返回（任务参数倍率为 "Task parameter: <key>"）。
func LabelZh(label string) string {
	if zh, ok := labelZh[label]; ok {
		return zh
	}
	if strings.HasPrefix(label, "Task parameter: ") {
		return "参数倍率 " + strings.TrimPrefix(label, "Task parameter: ")
	}
	if strings.HasPrefix(label, "Price parameter: ") {
		return "价格参数 " + strings.TrimPrefix(label, "Price parameter: ")
	}
	return label
}

var modeZh = map[string]string{
	ModeRatio:           "按量（倍率）",
	ModePerCall:         "按次",
	ModeTieredExpr:      "表达式/阶梯",
	ModeFlatPrice:       "固定单价",
	ModeAudioSeconds:    "按音频秒数",
	ModeDurationSeconds: "按时长",
	ModeTask:            "任务",
	ModeTaskSettle:      "任务结算",
	ModeRefund:          "退款",
	ModeViolationFee:    "违规扣费",
	ModeBatchFile:       "批量文件",
}

// ModeZh 返回计费方式的中文名称。
func ModeZh(mode string) string {
	if zh, ok := modeZh[mode]; ok {
		return zh
	}
	return mode
}

var flagZh = map[string]string{
	FlagInputEstimated:          "输入用量为本地估算",
	FlagOutputEstimated:         "输出用量为本地估算",
	FlagNoUpstreamUsage:         "上游未返回用量",
	FlagStreamInterruptedOutput: "流式中途中断，按已送达内容计费",
	FlagUnitemized:              "此计费方式没有逐项明细，按实际扣费记录",
}

// FlagZh 返回标记的中文说明。
func FlagZh(flag string) string {
	if zh, ok := flagZh[flag]; ok {
		return zh
	}
	return flag
}

// SessionSourceCode 把渠道亲和的取值来源换成来源代码（写进 billing_breakdown.session.source）。
// 只认常见的客户端会话字段，其余只给出来源类别，不保存站点配置的具体字段路径。
func SessionSourceCode(keySource, keyKey, keyPath string) string {
	path := strings.ToLower(strings.TrimSpace(keyPath))
	key := strings.ToLower(strings.TrimSpace(keyKey))
	switch strings.TrimSpace(keySource) {
	case "gjson":
		switch {
		case path == "prompt_cache_key":
			return "prompt_cache_key"
		case path == "metadata.user_id":
			return "metadata.user_id"
		case strings.Contains(path, "session") || strings.Contains(path, "conversation"):
			return "session_id"
		}
		return "body_field"
	case "request_header":
		if strings.Contains(key, "session") || strings.Contains(key, "conversation") {
			return "session_header"
		}
		return "header"
	case "context_int", "context_string":
		return "account_context"
	case "":
		return ""
	}
	return "other"
}

var sessionSourceZh = map[string]string{
	"prompt_cache_key": "prompt_cache_key",
	"metadata.user_id": "会话 ID（metadata.user_id）",
	"session_id":       "会话 ID",
	"body_field":       "请求体字段",
	"session_header":   "会话 ID（请求头）",
	"header":           "请求头",
	"account_context":  "账号上下文",
	"other":            "其他",
}

// SessionSourceZh 返回来源代码的通俗中文名称（不认识的原样返回）。
func SessionSourceZh(code string) string {
	if zh, ok := sessionSourceZh[code]; ok {
		return zh
	}
	return code
}

// ExprItemLabel 返回表达式计费项的显示标签（与前端缓存写入标签判定一致）。
func ExprItemLabel(key string, used map[string]bool, modelName string) string {
	mode := cachePricingMode(used, modelName)
	for _, v := range pricingVars {
		if v.key == key {
			return cachePriceShortLabel(v, mode)
		}
	}
	return key
}

// PricingVarKeys 是表达式计费变量的固定顺序（计费过程按这个顺序列出）。
func PricingVarKeys() []string {
	keys := make([]string, 0, len(pricingVars))
	for _, v := range pricingVars {
		keys = append(keys, v.key)
	}
	return keys
}

// TimeMultiplierAt 返回表达式在某时刻生效的分时倍率；没有分时规则时 ok=false。
func TimeMultiplierAt(expr string, unix int64) (float64, bool) {
	return timeMultiplierAt(expr, time.Unix(unix, 0))
}

// FormatNumber 输出不带多余尾零的数字（最多 10 位小数，消除浮点噪声）。
func FormatNumber(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return ""
	}
	r := math.Round(v*1e10) / 1e10
	if r == 0 {
		r = 0 // 去掉 -0
	}
	return strconv.FormatFloat(r, 'f', -1, 64)
}

// FormatTokens 输出带千分位的数量。
func FormatTokens(v float64) string {
	s := FormatNumber(v)
	intPart, frac := s, ""
	if i := strings.IndexByte(s, '.'); i >= 0 {
		intPart, frac = s[:i], s[i:]
	}
	neg := strings.HasPrefix(intPart, "-")
	intPart = strings.TrimPrefix(intPart, "-")
	var sb strings.Builder
	for i, c := range intPart {
		if i > 0 && (len(intPart)-i)%3 == 0 {
			sb.WriteByte(',')
		}
		sb.WriteRune(c)
	}
	out := sb.String() + frac
	if neg {
		out = "-" + out
	}
	return out
}

func yuan(v float64) string { return FormatNumber(v) + "元" }

func unitZh(unit string) string {
	switch unit {
	case UnitTokens:
		return "tokens"
	case UnitCalls:
		return "次"
	case UnitSeconds:
		return "秒"
	}
	return ""
}

func perZh(it Item) string {
	switch {
	case it.Unit == UnitTokens && it.Per == 1_000_000:
		return "/百万tokens"
	case it.Per == 1000:
		return "/千" + unitZh(it.Unit)
	case it.Per == 1 && it.Unit != UnitQuota && it.Unit != "":
		return "/" + unitZh(it.Unit)
	}
	return ""
}

func itemLine(it Item) string {
	if it.Unit == UnitQuota {
		return LabelZh(it.Label) + " " + yuan(it.Amount)
	}
	return LabelZh(it.Label) + " " + FormatTokens(it.Qty) + " " + unitZh(it.Unit) + " × " + yuan(it.Price) + perZh(it) + " = " + yuan(it.Amount)
}

// TextZh 渲染「计费过程」中文文本，各步用「；」分隔。数值与日志详情的「计费过程」一致，
// 金额单位为元（站内 1 元 = 1 美元）。
func (b *Breakdown) TextZh() string {
	if b == nil {
		return ""
	}
	var parts []string
	labels := map[string]string{}
	for _, it := range b.Items {
		labels[it.Key] = LabelZh(it.Label)
	}
	for _, n := range b.Normalizations {
		raw := "输入Tokens"
		if n.VarName == "c" {
			raw = "输出Tokens"
		}
		s := raw + " " + FormatTokens(n.RawTokens)
		for _, d := range n.Deductions {
			name := labels[d.VarName]
			if name == "" {
				name = varLabelZh[d.VarName]
			}
			if name == "" {
				name = d.VarName
			}
			if d.Tokens < 0 {
				s += " + " + name + " " + FormatTokens(-d.Tokens)
			} else {
				s += " - " + name + " " + FormatTokens(d.Tokens)
			}
		}
		parts = append(parts, s+" = "+FormatTokens(n.NormalizedTokens)+" tokens")
	}
	if b.Mode == ModeTaskSettle && b.PreQuota != nil && b.ActualQuota != nil && b.QuotaPerUnit > 0 {
		parts = append(parts, "实际额度 "+yuan(float64(*b.ActualQuota)/b.QuotaPerUnit)+" - 预扣额度 "+yuan(float64(*b.PreQuota)/b.QuotaPerUnit)+" = 差额 "+yuan(float64(*b.ActualQuota-*b.PreQuota)/b.QuotaPerUnit))
	}
	for _, it := range b.Items {
		parts = append(parts, itemLine(it))
	}

	expr := yuan(b.Subtotal)
	steps := 0
	for _, m := range b.Multipliers {
		expr += " × " + LabelZh(m.Label) + " " + FormatNumber(m.Value)
		steps++
	}
	if len(b.Extras) > 0 {
		for _, e := range b.Extras {
			parts = append(parts, itemLine(e))
		}
		if steps > 0 {
			expr = "(" + expr + ")"
		}
		for _, e := range b.Extras {
			expr += " + " + yuan(e.Amount)
		}
		steps++
	}
	if !b.GroupIncluded && b.GroupRatio != 1 {
		if steps > 0 {
			expr = "(" + expr + ")"
		}
		label := "分组倍率"
		if b.UserGroupRatio {
			label = "用户专属倍率"
		}
		expr += " × " + label + " " + FormatNumber(b.GroupRatio)
		steps++
	}
	for _, p := range b.Post {
		expr += " × " + LabelZh(p.Label) + " " + FormatNumber(p.Value)
		steps++
	}
	if steps > 0 {
		parts = append(parts, expr+" = "+yuan(b.Total))
	} else {
		parts = append(parts, "合计 "+yuan(b.Total))
	}
	if b.GroupIncluded && b.GroupRatio != 1 && b.GroupRatio != 0 {
		parts = append(parts, "（以上金额已含分组倍率 "+FormatNumber(b.GroupRatio)+"）")
	}
	switch b.Adjust {
	case AdjustMinOne:
		parts = append(parts, "不足最低收费，按 1 额度收取")
	case AdjustNoUsage:
		parts = append(parts, "上游未返回用量，本次不扣费")
	case AdjustClamped:
		parts = append(parts, "超出额度上限，按上限收取")
	}
	return strings.Join(parts, "；")
}
