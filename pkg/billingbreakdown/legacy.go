package billingbreakdown

// eflow: 前端 web/src/features/usage-logs/lib/format.ts 中 buildBillingFormula /
// getTieredBillingSummary 的 Go 移植，用于没有 billing_breakdown 的旧日志。
// 只做与前端一致的事后重建：按已知单价 × 已知 token 数相加，再乘分时倍率与分组倍率，
// 不执行计费表达式。改这里必须同步改前端，并更新共用夹具
// web/src/features/usage-logs/lib/billing-formula-cases.json（两边测试都读它）。

import (
	"encoding/base64"
	"math"
	"strings"
	"time"
	"unicode/utf8"
)

// LegacyLog 是重建计费过程需要的日志标量列。
type LegacyLog struct {
	ModelName        string
	PromptTokens     int
	CompletionTokens int
	CreatedAt        int64
}

// FormulaTerm 是计费过程的一项，例如「缓存读取 1,024 tokens × $1.3/M」。
// VarLabel 是前端 i18n 键（英文），中文见 TermLabelZh。
type FormulaTerm struct {
	VarName            string  `json:"varName"`
	VarLabel           string  `json:"varLabel"`
	Tokens             float64 `json:"tokens"`
	PricePerMillionUSD float64 `json:"pricePerMillionUSD"`
	ProductUSD         float64 `json:"productUSD"`
}

type TokenDeduction struct {
	VarName string  `json:"varName"`
	Tokens  float64 `json:"tokens"`
}

type TokenNormalization struct {
	VarName          string           `json:"varName"`
	RawTokens        float64          `json:"rawTokens"`
	Deductions       []TokenDeduction `json:"deductions"`
	NormalizedTokens float64          `json:"normalizedTokens"`
}

// Formula 与前端 BillingFormula 字段一一对应。
type Formula struct {
	Terms                     []FormulaTerm        `json:"terms"`
	TokenNormalizations       []TokenNormalization `json:"tokenNormalizations"`
	SubtotalUSD               float64              `json:"subtotalUSD"`
	TimeMultiplier            *float64             `json:"timeMultiplier"`
	GroupRatio                *float64             `json:"groupRatio"`
	GroupRatioIsUserExclusive bool                 `json:"groupRatioIsUserExclusive"`
	TotalUSD                  float64              `json:"totalUSD"`
	CacheHitRate              *float64             `json:"cacheHitRate"`
}

// Other 是日志 other 字段解码后的对象（encoding/json 默认解码，数字为 float64）。
type Other map[string]any

// num 对应前端 `x != null` 且为数字。
func (o Other) num(key string) (float64, bool) {
	v, ok := o[key].(float64)
	return v, ok
}

// orZero 对应前端 `x || 0`。
func (o Other) orZero(key string) float64 {
	v, ok := o[key].(float64)
	if !ok || math.IsNaN(v) {
		return 0
	}
	return v
}

func (o Other) str(key string) string {
	s, _ := o[key].(string)
	return s
}

func (o Other) isTrue(key string) bool {
	b, ok := o[key].(bool)
	return ok && b
}

func (o Other) present(key string) bool {
	v, ok := o[key]
	return ok && v != nil
}

func isFinite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

// Number 返回数字字段（不存在或不是数字时 ok=false）。
func (o Other) Number(key string) (float64, bool) { return o.num(key) }

// OrZero 返回数字字段，缺失时为 0。
func (o Other) OrZero(key string) float64 { return o.orZero(key) }

// String 返回字符串字段。
func (o Other) String(key string) string { return o.str(key) }

// True 判断布尔字段是否为 true。
func (o Other) True(key string) bool { return o.isTrue(key) }

// Object 返回对象字段（不是对象时为 nil）。
func (o Other) Object(key string) Other {
	m, _ := o[key].(map[string]any)
	return m
}

// decodeExprB64 对应前端 decodeBillingExprB64：缺失或无法解码时返回空串。
func decodeExprB64(b64 string) string {
	if b64 == "" {
		return ""
	}
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return ""
	}
	if !utf8.Valid(raw) {
		return strings.ToValidUTF8(string(raw), string(utf8.RuneError))
	}
	return string(raw)
}

type tieredSummary struct {
	tier       parsedTier
	cacheMode  string
	priceByVar map[string]float64 // 只含 > 0 的价格（缓存类在没有缓存 token 时不含）
}

func hasAnyCacheTokens(o Other) bool {
	return o.orZero("cache_tokens") > 0 || o.orZero("cache_creation_tokens") > 0 ||
		o.orZero("cache_creation_tokens_5m") > 0 || o.orZero("cache_creation_tokens_1h") > 0 ||
		o.orZero("cache_creation_tokens_12h") > 0
}

func isExpressionMode(o Other) bool {
	mode := o.str("billing_mode")
	return mode == "tiered_expr" || mode == "flat_price"
}

func getTieredBillingSummary(o Other, modelName string) (tieredSummary, bool) {
	if !isExpressionMode(o) {
		return tieredSummary{}, false
	}
	expr := decodeExprB64(o.str("expr_b64"))
	if expr == "" {
		return tieredSummary{}, false
	}
	tiers := parseTiersFromExpr(expr)
	tier, ok := resolveMatchedTier(tiers, o.str("matched_tier"))
	if !ok {
		return tieredSummary{}, false
	}
	cachePresent := hasAnyCacheTokens(o)
	prices := map[string]float64{}
	for _, v := range pricingVars {
		if v.group == "cache" && !cachePresent {
			continue
		}
		price := tier.prices[v.key]
		if isFinite(price) && price > 0 {
			prices[v.key] = price
		}
	}
	return tieredSummary{tier: tier, cacheMode: tierCachePricingMode(tiers, modelName), priceByVar: prices}, true
}

// ---------------------------------------------------------------------------
// cache-pricing.ts
// ---------------------------------------------------------------------------

func cachePricingMode(used map[string]bool, modelName string) string {
	model := strings.ToLower(modelName)
	modelMode := ""
	switch {
	case strings.Contains(model, "claude"):
		modelMode = "claude"
	case strings.Contains(model, "gpt"):
		modelMode = "gpt"
	case strings.Contains(model, "gemini"):
		modelMode = "generic"
	}
	claudeWrite, gptWrite := used["cc1h"], used["cc12h"]
	if claudeWrite && gptWrite {
		return "custom"
	}
	if claudeWrite {
		if modelMode != "" && modelMode != "claude" {
			return "custom"
		}
		return "claude"
	}
	if gptWrite {
		if modelMode != "" && modelMode != "gpt" {
			return "custom"
		}
		return "gpt"
	}
	if used["cc"] {
		if modelMode == "gpt" || modelMode == "claude" {
			return modelMode
		}
		return "custom"
	}
	if modelMode == "" {
		return "generic"
	}
	return modelMode
}

func tierCachePricingMode(tiers []parsedTier, modelName string) string {
	used := map[string]bool{}
	for _, v := range pricingVars {
		for _, t := range tiers {
			if t.prices[v.key] > 0 {
				used[v.key] = true
				break
			}
		}
	}
	return cachePricingMode(used, modelName)
}

func cachePriceShortLabel(v billingVar, mode string) string {
	switch {
	case v.key == "cc" && mode == "gpt":
		return "Cache Write (30m)"
	case v.key == "cc" && mode == "claude":
		return "Cache Write (5m)"
	case v.key == "cc":
		return "Cache Write"
	case v.key == "cc1h" && mode != "claude":
		return "Cache Write (Claude 1h)"
	case v.key == "cc12h" && mode != "gpt":
		return "Cache Write (GPT 12h)"
	}
	return v.shortLabel
}

// ---------------------------------------------------------------------------
// format.ts
// ---------------------------------------------------------------------------

type imageTokenDetails struct{ input, output float64 }

func getImageTokenDetails(o Other) imageTokenDetails {
	if o.present("image_input") {
		return imageTokenDetails{input: o.orZero("image_input"), output: o.orZero("image_output")}
	}
	return imageTokenDetails{input: o.orZero("image_output")}
}

// ImageTokens 返回图片输入 / 输出 token（兼容旧日志把输入写在 image_output 的情况）。
func ImageTokens(o Other) (input, output float64) {
	d := getImageTokenDetails(o)
	return d.input, d.output
}

func cacheCreation5mTokens(o Other) float64 {
	total := o.orZero("cache_creation_tokens")
	t5 := o.orZero("cache_creation_tokens_5m")
	t1 := o.orZero("cache_creation_tokens_1h")
	return t5 + math.Max(total-t5-t1, 0)
}

func extractTokensByVar(log LegacyLog, o Other, prices map[string]float64) (map[string]float64, []TokenNormalization) {
	isClaude := o.isTrue("claude")
	cacheRead := o.orZero("cache_tokens")
	cache5m := cacheCreation5mTokens(o)
	cache1h := o.orZero("cache_creation_tokens_1h")
	audioIn := o.orZero("audio_input")
	audioOut := o.orZero("audio_output")
	img := getImageTokenDetails(o)
	priced := func(key string) bool { return prices[key] > 0 }
	cache12h := 0.0
	if !isClaude && priced("cc12h") {
		cache12h = o.orZero("cache_creation_tokens_12h")
	}
	cacheShort := math.Max(cache5m-cache12h, 0)
	imageCache := 0.0
	if !isClaude && priced("img_cr") {
		imageCache = math.Min(o.orZero("image_cache_tokens"), cacheRead)
	}

	p := float64(log.PromptTokens)
	c := float64(log.CompletionTokens)
	var promptDeductions, completionDeductions []TokenDeduction
	if !isClaude {
		deductPrompt := func(key string, tokens float64) {
			if !priced(key) || tokens <= 0 {
				return
			}
			p -= tokens
			promptDeductions = append(promptDeductions, TokenDeduction{VarName: key, Tokens: tokens})
		}
		deductCompletion := func(key string, tokens float64) {
			if !priced(key) || tokens <= 0 {
				return
			}
			c -= tokens
			completionDeductions = append(completionDeductions, TokenDeduction{VarName: key, Tokens: tokens})
		}
		deductPrompt("cr", cacheRead-imageCache)
		deductPrompt("cc", cacheShort)
		deductPrompt("cc1h", cache1h)
		deductPrompt("cc12h", cache12h)
		deductPrompt("img", img.input-imageCache)
		deductPrompt("img_cr", imageCache)
		deductPrompt("ai", audioIn)
		deductCompletion("img_o", img.output)
		deductCompletion("ao", audioOut)
		p = math.Max(0, p)
		c = math.Max(0, c)
	}

	normalizations := []TokenNormalization{}
	if len(promptDeductions) > 0 {
		normalizations = append(normalizations, TokenNormalization{VarName: "p", RawTokens: float64(log.PromptTokens), Deductions: promptDeductions, NormalizedTokens: p})
	}
	if len(completionDeductions) > 0 {
		normalizations = append(normalizations, TokenNormalization{VarName: "c", RawTokens: float64(log.CompletionTokens), Deductions: completionDeductions, NormalizedTokens: c})
	}
	return map[string]float64{
		"p":      p,
		"c":      c,
		"cr":     cacheRead - imageCache,
		"cc":     cacheShort,
		"cc1h":   cache1h,
		"cc12h":  cache12h,
		"img":    img.input - imageCache,
		"img_cr": imageCache,
		"img_o":  img.output,
		"ai":     audioIn,
		"ao":     audioOut,
	}, normalizations
}

func extractPricesByVar(o Other) map[string]float64 {
	if isExpressionMode(o) {
		summary, ok := getTieredBillingSummary(o, "")
		if !ok {
			return map[string]float64{}
		}
		return summary.priceByVar
	}
	modelRatio, ok := o.num("model_ratio")
	if !ok {
		return map[string]float64{}
	}
	base := modelRatio * 2.0
	out := map[string]float64{"p": base}
	if v, ok := o.num("completion_ratio"); ok {
		out["c"] = base * v
	}
	if v, ok := o.num("cache_ratio"); ok && v != 1 {
		out["cr"] = base * v
	}
	if v, ok := o.num("cache_creation_ratio_5m"); ok && v != 0 {
		out["cc"] = base * v
	} else if v, ok := o.num("cache_creation_ratio"); ok && v != 1 {
		out["cc"] = base * v
	}
	if v, ok := o.num("cache_creation_ratio_1h"); ok && v != 0 {
		out["cc1h"] = base * v
	}
	if v, ok := o.num("audio_ratio"); ok && v != 1 {
		out["ai"] = base * v
	}
	if v, ok := o.num("audio_completion_ratio"); ok && v != 1 {
		out["ao"] = base * v
	}
	if v, ok := o.num("image_ratio"); ok && v != 1 {
		out["img"] = base * v
	}
	return out
}

// BuildLegacyFormula 对应前端 buildBillingFormula：按次、按秒等非加和计费，或数据不全时返回 nil。
func BuildLegacyFormula(log LegacyLog, o Other) *Formula {
	if o == nil {
		return nil
	}
	mode := o.str("billing_mode")
	isExpr := isExpressionMode(o)
	if mode == "audio_seconds" || mode == "duration_seconds" {
		return nil
	}
	if !isExpr {
		if price, ok := o.num("model_price"); ok && price > 0 {
			return nil
		}
		if _, ok := o.num("model_ratio"); !ok {
			return nil
		}
	}
	prices := extractPricesByVar(o)
	if len(prices) == 0 {
		return nil
	}
	tokens, normalizations := extractTokensByVar(log, o, prices)

	var cacheMode string
	if isExpr {
		cacheMode = "custom"
		if s, ok := getTieredBillingSummary(o, log.ModelName); ok {
			cacheMode = s.cacheMode
		}
	} else {
		used := map[string]bool{}
		for k := range prices {
			used[k] = true
		}
		cacheMode = cachePricingMode(used, log.ModelName)
	}
	if cacheMode == "gpt" && prices["cc12h"] == 0 && o.orZero("cache_creation_tokens_12h") > 0 {
		cacheMode = "custom"
	}

	terms := []FormulaTerm{}
	for _, v := range pricingVars {
		t := tokens[v.key]
		price := prices[v.key]
		if t <= 0 || price <= 0 {
			continue
		}
		terms = append(terms, FormulaTerm{
			VarName:            v.key,
			VarLabel:           cachePriceShortLabel(v, cacheMode),
			Tokens:             t,
			PricePerMillionUSD: price,
			ProductUSD:         t * price / 1_000_000,
		})
	}
	if len(terms) == 0 {
		return nil
	}
	subtotal := 0.0
	for _, t := range terms {
		subtotal += t.ProductUSD
	}

	userGR, hasUserGR := o.num("user_group_ratio")
	isUserExclusive := hasUserGR && isFinite(userGR) && userGR != -1
	var groupRatio *float64
	if isUserExclusive {
		v := userGR
		groupRatio = &v
	} else if gr, ok := o.num("group_ratio"); ok && isFinite(gr) {
		v := gr
		groupRatio = &v
	}

	var timeMultiplier *float64
	if isExpr && log.CreatedAt > 0 {
		if m, ok := timeMultiplierAt(decodeExprB64(o.str("expr_b64")), time.Unix(log.CreatedAt, 0)); ok && isFinite(m) && m != 1 {
			v := m
			timeMultiplier = &v
		}
	}
	total := subtotal
	if timeMultiplier != nil {
		total *= *timeMultiplier
	}
	if groupRatio != nil {
		total *= *groupRatio
	}

	cr := o.orZero("cache_tokens")
	cc := cacheCreation5mTokens(o)
	cc1h := o.orZero("cache_creation_tokens_1h")
	audioIn := o.orZero("audio_input")
	pTokens := float64(log.PromptTokens)
	if !o.isTrue("claude") {
		pTokens = math.Max(0, pTokens-cr-cc-cc1h-audioIn)
	}
	var cacheHitRate *float64
	if denom := pTokens + cr + cc; denom > 0 && cr > 0 {
		v := cr / denom
		cacheHitRate = &v
	}

	return &Formula{
		Terms:                     terms,
		TokenNormalizations:       normalizations,
		SubtotalUSD:               subtotal,
		TimeMultiplier:            timeMultiplier,
		GroupRatio:                groupRatio,
		GroupRatioIsUserExclusive: isUserExclusive,
		TotalUSD:                  total,
		CacheHitRate:              cacheHitRate,
	}
}
