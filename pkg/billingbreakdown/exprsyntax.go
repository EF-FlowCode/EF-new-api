package billingbreakdown

// eflow: 旧日志「计费过程」重建用到的表达式文本解析，逐个移植自前端
// web/src/features/pricing/lib/expression-units.ts、billing-expr.ts、time-pricing.ts。
// 这里只做和前端完全相同的文本解析（取匹配档位的单价、分时倍率），不执行表达式；
// 前后端结果用同一份夹具 web/src/features/usage-logs/lib/billing-formula-cases.json 校验。

import (
	"encoding/json"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ---------------------------------------------------------------------------
// expression-units.ts
// ---------------------------------------------------------------------------

var exprVersionRe = regexp.MustCompile(`^v(\d+):((?s:.)*)$`)

func expressionVersion(expression string) (int, string) {
	text := strings.TrimSpace(expression)
	if m := exprVersionRe.FindStringSubmatch(text); m != nil {
		v, err := strconv.Atoi(m[1])
		if err != nil {
			return -1, m[2]
		}
		return v, m[2]
	}
	return 1, text
}

// matchingParen 返回 open 处 '(' 对应的 ')' 下标，跳过字符串与注释。
func matchingParen(text string, open int) int {
	depth := 0
	quote := byte(0)
	lineComment, blockComment := false, false
	for i := open; i < len(text); i++ {
		ch := text[i]
		var next byte
		if i+1 < len(text) {
			next = text[i+1]
		}
		if lineComment {
			if ch == '\n' {
				lineComment = false
			}
			continue
		}
		if blockComment {
			if ch == '*' && next == '/' {
				blockComment = false
				i++
			}
			continue
		}
		if quote != 0 {
			if ch == '\\' {
				i++
			} else if ch == quote {
				quote = 0
			}
			continue
		}
		switch {
		case ch == '/' && next == '/':
			lineComment = true
			i++
		case ch == '/' && next == '*':
			blockComment = true
			i++
		case ch == '"' || ch == '\'' || ch == '`':
			quote = ch
		case ch == '(':
			depth++
		case ch == ')':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func unwrapExprParens(expression string) string {
	text := strings.TrimSpace(expression)
	for strings.HasPrefix(text, "(") && matchingParen(text, 0) == len(text)-1 {
		text = strings.TrimSpace(text[1 : len(text)-1])
	}
	return text
}

var exprNumberLiteralRe = regexp.MustCompile(`^(?:0[xX][\da-fA-F_]+|0[oO][0-7_]+|0[bB][01_]+|\d[\d_]*(?:\.[\d_]*)?(?:[eE][+-]?[\d_]+)?)$`)

func exprNumberLiteral(text string) (float64, bool) {
	literal := strings.TrimSpace(text)
	if !exprNumberLiteralRe.MatchString(literal) {
		return 0, false
	}
	clean := strings.ReplaceAll(literal, "_", "")
	if len(clean) > 1 && clean[0] == '0' && strings.ContainsAny(clean[1:2], "xXoObB") {
		v, err := strconv.ParseInt(clean, 0, 64)
		if err != nil {
			return 0, false
		}
		return float64(v), true
	}
	v, ok := jsNumber(clean)
	if !ok || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}

var (
	leadingCallRe    = regexp.MustCompile(`^[A-Za-z_$][\w$]*\s*\(`)
	exprCommentRe    = regexp.MustCompile(`//[^\n]*|/\*(?s:.)*?\*/`)
	trailingDivideRe = regexp.MustCompile(`^\s*/\s*(\S+)\s*$`)
)

// legacyExpressionView 返回 v2 金额表达式的按百万计价视图（v1 原样返回）；
// 拿不到时返回 ok=false。与前端 legacyExpressionView 一致。
func legacyExpressionView(expression string) (string, bool) {
	version, body := expressionVersion(expression)
	if version == 1 {
		return body, true
	}
	if version != 2 {
		return "", false
	}
	text := unwrapExprParens(body)
	call := leadingCallRe.FindString(text)
	grouped := strings.HasPrefix(text, "(")
	if !grouped && call == "" {
		return "", false
	}
	openIdx := 0
	if !grouped {
		openIdx = len(call) - 1
	}
	closeIdx := matchingParen(text, openIdx)
	if closeIdx < 0 {
		return "", false
	}
	rest := exprCommentRe.ReplaceAllString(text[closeIdx+1:], " ")
	m := trailingDivideRe.FindStringSubmatch(rest)
	if m == nil {
		return "", false
	}
	if v, ok := exprNumberLiteral(m[1]); !ok || v != 1_000_000 {
		return "", false
	}
	if grouped {
		return strings.TrimSpace(text[1:closeIdx]), true
	}
	return text[:closeIdx+1], true
}

func toAmountExpression(expression string) string {
	if strings.TrimSpace(expression) == "" {
		return expression
	}
	version, body := expressionVersion(expression)
	if version != 1 {
		return expression
	}
	return "v2:(" + body + "\n) / 1000000"
}

// jsNumber 近似 JavaScript Number(text)：整串必须是十进制数字字面量。
func jsNumber(text string) (float64, bool) {
	t := strings.TrimSpace(text)
	if t == "" {
		return 0, true
	}
	v, err := strconv.ParseFloat(t, 64)
	if err != nil {
		if ne, ok := err.(*strconv.NumError); ok && ne.Err == strconv.ErrRange {
			return v, true
		}
		return math.NaN(), false
	}
	return v, true
}

// ---------------------------------------------------------------------------
// billing-expr.ts：变量表与档位解析
// ---------------------------------------------------------------------------

type billingVar struct {
	key        string
	field      string
	label      string
	shortLabel string
	group      string
}

// pricingVars 对应前端 BILLING_PRICING_VARS（顺序即计费过程的显示顺序）。
var pricingVars = []billingVar{
	{key: "p", field: "inputPrice", label: "Input price", shortLabel: "Input"},
	{key: "c", field: "outputPrice", label: "Completion price", shortLabel: "Output"},
	{key: "cr", field: "cacheReadPrice", label: "Cache read price", shortLabel: "Cache Read", group: "cache"},
	{key: "cc", field: "cacheCreatePrice", label: "Cache create price", shortLabel: "Cache Write (5m)", group: "cache"},
	{key: "cc1h", field: "cacheCreate1hPrice", label: "Cache create (1h) price", shortLabel: "Cache Write (1h)", group: "cache"},
	{key: "cc12h", field: "cacheCreate12hPrice", label: "Cache create (12h) price", shortLabel: "Cache Write (12h)", group: "cache"},
	{key: "img", field: "imagePrice", label: "Image input price", shortLabel: "Image In", group: "media"},
	{key: "img_cr", field: "imageCacheReadPrice", label: "Image cache read price", shortLabel: "Image Cache Read", group: "media"},
	{key: "img_o", field: "imageOutputPrice", label: "Image output price", shortLabel: "Image Out", group: "media"},
	{key: "ai", field: "audioInputPrice", label: "Audio input price", shortLabel: "Audio In", group: "media"},
	{key: "ao", field: "audioOutputPrice", label: "Audio output price", shortLabel: "Audio Out", group: "media"},
}

var billingVarRe = regexp.MustCompile(`\b(p|c|cr|cc|cc1h|cc12h|img|img_cr|img_o|ai|ao)\s*\*\s*([\d.eE+-]+)`)

// parsedTier 是一个 tier(...) 档位：label 与各变量系数（未出现的变量为 0）。
type parsedTier struct {
	label  string
	prices map[string]float64 // key = 变量名
}

func parseTierBody(body string) map[string]float64 {
	coeffs := map[string]float64{}
	seen := map[string]bool{}
	for _, m := range billingVarRe.FindAllStringSubmatch(body, -1) {
		if seen[m[1]] {
			continue
		}
		seen[m[1]] = true
		v, ok := jsNumber(m[2])
		if !ok || math.IsNaN(v) {
			v = 0
		}
		coeffs[m[1]] = v
	}
	out := make(map[string]float64, len(pricingVars))
	for _, v := range pricingVars {
		out[v.key] = coeffs[v.key]
	}
	return out
}

func findBalancedClose(s string, open int) int {
	depth := 0
	for i := open; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func isIdentByte(b byte) bool {
	return b == '_' || (b >= '0' && b <= '9') || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

func isSpaceByte(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '\f' || b == '\v'
}

type tierCall struct {
	start, end int
	label      string
	body       string
}

func findTierCalls(body string) []tierCall {
	var out []tierCall
	i := 0
	for i < len(body) {
		rel := strings.Index(body[i:], "tier(")
		if rel < 0 {
			break
		}
		idx := i + rel
		if idx > 0 && isIdentByte(body[idx-1]) {
			i = idx + 1
			continue
		}
		openParen := idx + 4
		closeParen := findBalancedClose(body, openParen)
		if closeParen < 0 {
			break
		}
		args := body[openParen+1 : closeParen]
		if len(args) == 0 || args[0] != '"' {
			i = closeParen + 1
			continue
		}
		lblEnd := 1
		for lblEnd < len(args) && args[lblEnd] != '"' {
			if args[lblEnd] == '\\' {
				lblEnd++
			}
			lblEnd++
		}
		if lblEnd >= len(args) {
			break
		}
		label := args[1:lblEnd]
		rest := lblEnd + 1
		for rest < len(args) && isSpaceByte(args[rest]) {
			rest++
		}
		if rest >= len(args) || args[rest] != ',' {
			i = closeParen + 1
			continue
		}
		rest++
		for rest < len(args) && isSpaceByte(args[rest]) {
			rest++
		}
		out = append(out, tierCall{start: idx, end: closeParen, label: label, body: strings.TrimSpace(args[rest:])})
		i = closeParen + 1
	}
	return out
}

func parseTiersFromExpr(expr string) []parsedTier {
	if expr == "" {
		return nil
	}
	body, ok := legacyExpressionView(expr)
	if !ok {
		return nil
	}
	calls := findTierCalls(body)
	tiers := make([]parsedTier, 0, len(calls))
	for _, call := range calls {
		tiers = append(tiers, parsedTier{label: call.label, prices: parseTierBody(call.body)})
	}
	return tiers
}

var (
	tierLabelLtRe = regexp.MustCompile(`<[=＝]?|≤|＜[=＝]?`)
	tierLabelGtRe = regexp.MustCompile(`>[=＝]?|≥|＞[=＝]?`)
	tierLabelWsRe = regexp.MustCompile(`\s+`)
)

func normalizeTierLabel(label string) string {
	if label == "" {
		return ""
	}
	label = tierLabelLtRe.ReplaceAllString(label, "<")
	label = tierLabelGtRe.ReplaceAllString(label, ">")
	label = tierLabelWsRe.ReplaceAllString(label, "")
	return strings.ToLower(label)
}

func resolveMatchedTier(tiers []parsedTier, matched string) (parsedTier, bool) {
	if len(tiers) == 0 || matched == "" {
		return parsedTier{}, false
	}
	want := normalizeTierLabel(matched)
	for _, t := range tiers {
		l := normalizeTierLabel(t.label)
		if l == want && l != "" {
			return t, true
		}
	}
	return parsedTier{}, false
}

// ---------------------------------------------------------------------------
// billing-expr.ts：请求规则（分时倍率）解析
// ---------------------------------------------------------------------------

func splitTopLevel(expr, sep string) []string {
	var parts []string
	start, depth := 0, 0
	for i := 0; i < len(expr); i++ {
		c := expr[i]
		if c == '(' {
			depth++
		}
		if c == ')' {
			depth--
		}
		if depth == 0 && strings.HasPrefix(expr[i:], sep) {
			parts = append(parts, strings.TrimSpace(expr[start:i]))
			start = i + len(sep)
			i += len(sep) - 1
		}
	}
	parts = append(parts, strings.TrimSpace(expr[start:]))
	out := parts[:0]
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

var numericLiteralRe = regexp.MustCompile(`^-?(?:\d+\.?\d*|\.\d+)(?:[eE][+-]?\d+)?$`)

var timeFuncRanges = map[string][2]int{
	"hour":    {0, 23},
	"minute":  {0, 59},
	"weekday": {0, 6},
	"month":   {1, 12},
	"day":     {1, 31},
}

func isTimeValueInRange(timeFunc, text string) bool {
	if !numericLiteralRe.MatchString(text) {
		return false
	}
	v, ok := jsNumber(text)
	if !ok || v != math.Trunc(v) || math.IsInf(v, 0) {
		return false
	}
	r := timeFuncRanges[timeFunc]
	return v >= float64(r[0]) && v <= float64(r[1])
}

const (
	matchEq       = "eq"
	matchContains = "contains"
	matchGt       = "gt"
	matchGte      = "gte"
	matchLt       = "lt"
	matchLte      = "lte"
	matchExists   = "exists"
	matchRange    = "range"
)

type requestCondition struct {
	source        string // time | param | header
	timeFunc      string
	timezone      string
	mode          string
	value         string
	rangeStart    string
	rangeEnd      string
	rangeOperator string
}

type requestRuleGroup struct {
	conditions []requestCondition
	multiplier string
}

const timeFuncAlt = `(hour|minute|weekday|month|day)`

var (
	timeRangeRe       = regexp.MustCompile(`^` + timeFuncAlt + `\("([^"]+)"\) >= ([\d.eE+-]+) (&&|\|\|) ` + timeFuncAlt + `\("([^"]+)"\) < ([\d.eE+-]+)$`)
	timeRangeParenRe  = regexp.MustCompile(`^\(` + timeFuncAlt + `\("([^"]+)"\) >= ([\d.eE+-]+) (&&|\|\|) ` + timeFuncAlt + `\("([^"]+)"\) < ([\d.eE+-]+)\)$`)
	timeSingleRe      = regexp.MustCompile(`^` + timeFuncAlt + `\("([^"]+)"\) (==|>=|<) ([\d.eE+-]+)$`)
	timeRangeScanRe   = regexp.MustCompile(timeFuncAlt + `\("([^"]+)"\)\s*>=\s*([\d.eE+-]+)\s*(&&|\|\|)\s*` + timeFuncAlt + `\("([^"]+)"\)\s*<\s*([\d.eE+-]+)`)
	headerExistsRe    = regexp.MustCompile(`^header\("([^"]+)"\) != ""$`)
	paramExistsRe     = regexp.MustCompile(`^param\("([^"]+)"\) != nil$`)
	headerContainsRe  = regexp.MustCompile(`^has\(header\("([^"]+)"\), ("(?:[^"\\]|\\.)*")\)$`)
	paramContainsRe   = regexp.MustCompile(`^param\("([^"]+)"\) != nil && has\(param\("([^"]+)"\), ("(?:[^"\\]|\\.)*")\)$`)
	paramCompareRe    = regexp.MustCompile(`^param\("([^"]+)"\) != nil && param\("([^"]+)"\) (>|>=|<|<=) ([\d.eE+-]+)$`)
	sourceEqualRe     = regexp.MustCompile(`^(param|header)\("([^"]+)"\) == (.+)$`)
	ruleGroupFactorRe = regexp.MustCompile(`^(?s)\((.+) \? ([\d.eE+-]+) : 1\)$`)
)

func canonicalTimeRangeOperator(start, end string) string {
	s, _ := jsNumber(start)
	e, _ := jsNumber(end)
	if s > e {
		return "||"
	}
	return "&&"
}

func tryParseTimeCondition(expr string) (requestCondition, bool) {
	m := timeRangeRe.FindStringSubmatch(expr)
	if m == nil {
		m = timeRangeParenRe.FindStringSubmatch(expr)
	}
	// 前端正则用反向引用要求两段是同一个时间函数、同一个时区，Go 正则不支持反向引用，这里显式比较。
	if m != nil && m[5] == m[1] && m[6] == m[2] {
		if !isTimeValueInRange(m[1], m[3]) || !isTimeValueInRange(m[1], m[7]) {
			return requestCondition{}, false
		}
		return requestCondition{source: "time", timeFunc: m[1], timezone: m[2], mode: matchRange, rangeStart: m[3], rangeEnd: m[7], rangeOperator: m[4]}, true
	}
	if s := timeSingleRe.FindStringSubmatch(expr); s != nil {
		if !isTimeValueInRange(s[1], s[4]) {
			return requestCondition{}, false
		}
		mode := map[string]string{"==": matchEq, ">=": matchGte, "<": matchLt}[s[3]]
		if mode == "" {
			mode = matchEq
		}
		return requestCondition{source: "time", timeFunc: s[1], timezone: s[2], mode: mode, value: s[4]}, true
	}
	return requestCondition{}, false
}

func hasNonCanonicalTimeRange(expr string) bool {
	for _, m := range timeRangeScanRe.FindAllStringSubmatch(expr, -1) {
		if m[5] != m[1] || m[6] != m[2] {
			continue
		}
		if isTimeValueInRange(m[1], m[3]) && isTimeValueInRange(m[1], m[7]) && m[4] != canonicalTimeRangeOperator(m[3], m[7]) {
			return true
		}
	}
	return false
}

func jsonStringLiteral(text string) (string, bool) {
	var s string
	if err := json.Unmarshal([]byte(text), &s); err != nil {
		return "", false
	}
	return s, true
}

func parseExprLiteral(raw string) (string, bool) {
	text := strings.TrimSpace(raw)
	if text == "true" || text == "false" || numericLiteralRe.MatchString(text) {
		return text, true
	}
	var v any
	if err := json.Unmarshal([]byte(text), &v); err != nil || v == nil {
		return "", false
	}
	return text, true
}

func tryParseRequestCondition(expr string) (requestCondition, bool) {
	if tc, ok := tryParseTimeCondition(expr); ok {
		return tc, true
	}
	// 非时间条件只需判断能否解析（决定整组规则是否成立），不保留路径。
	if headerExistsRe.MatchString(expr) {
		return requestCondition{source: "header", mode: matchExists}, true
	}
	if paramExistsRe.MatchString(expr) {
		return requestCondition{source: "param", mode: matchExists}, true
	}
	if m := headerContainsRe.FindStringSubmatch(expr); m != nil {
		v, ok := jsonStringLiteral(m[2])
		if !ok {
			return requestCondition{}, false
		}
		return requestCondition{source: "header", mode: matchContains, value: v}, true
	}
	if m := paramContainsRe.FindStringSubmatch(expr); m != nil && m[1] == m[2] {
		v, ok := jsonStringLiteral(m[3])
		if !ok {
			return requestCondition{}, false
		}
		return requestCondition{source: "param", mode: matchContains, value: v}, true
	}
	if m := paramCompareRe.FindStringSubmatch(expr); m != nil && m[1] == m[2] {
		mode := map[string]string{">": matchGt, ">=": matchGte, "<": matchLt, "<=": matchLte}[m[3]]
		return requestCondition{source: "param", mode: mode, value: m[4]}, true
	}
	if m := sourceEqualRe.FindStringSubmatch(expr); m != nil {
		v, ok := parseExprLiteral(m[3])
		if !ok {
			return requestCondition{}, false
		}
		return requestCondition{source: m[1], mode: matchEq, value: v}, true
	}
	return requestCondition{}, false
}

func tryParseRuleGroupFactor(part string) (requestRuleGroup, bool) {
	m := ruleGroupFactorRe.FindStringSubmatch(part)
	if m == nil {
		return requestRuleGroup{}, false
	}
	conditionStr, multiplier := m[1], m[2]
	if whole, ok := tryParseTimeCondition(strings.TrimSpace(conditionStr)); ok {
		return requestRuleGroup{conditions: []requestCondition{whole}, multiplier: multiplier}, true
	}
	andParts := splitTopLevel(conditionStr, " && ")
	var conditions []requestCondition
	for i := 0; i < len(andParts); i++ {
		part := strings.TrimSpace(andParts[i])
		if i+1 < len(andParts) {
			next := strings.TrimSpace(andParts[i+1])
			if next != "" {
				lower, lok := tryParseTimeCondition(part)
				upper, uok := tryParseTimeCondition(next)
				if lok && uok && lower.source == "time" && upper.source == "time" &&
					lower.timeFunc == upper.timeFunc && lower.timezone == upper.timezone &&
					lower.mode == matchGte && upper.mode == matchLt {
					conditions = append(conditions, requestCondition{
						source: "time", timeFunc: lower.timeFunc, timezone: lower.timezone, mode: matchRange,
						rangeStart: lower.value, rangeEnd: upper.value, rangeOperator: "&&",
					})
					i++
					continue
				}
			}
		}
		cond, ok := tryParseRequestCondition(part)
		if !ok {
			return requestRuleGroup{}, false
		}
		conditions = append(conditions, cond)
	}
	if len(conditions) == 0 {
		return requestRuleGroup{}, false
	}
	return requestRuleGroup{conditions: conditions, multiplier: multiplier}, true
}

// tryParseRequestRuleExpr 返回 nil, false 表示解析失败；空串返回空切片、true。
func tryParseRequestRuleExpr(expr string) ([]requestRuleGroup, bool) {
	trimmed := strings.TrimSpace(expr)
	if trimmed == "" {
		return []requestRuleGroup{}, true
	}
	var groups []requestRuleGroup
	for _, part := range splitTopLevel(trimmed, " * ") {
		g, ok := tryParseRuleGroupFactor(part)
		if !ok {
			return nil, false
		}
		groups = append(groups, g)
	}
	return groups, true
}

func hasFullOuterParens(expr string) bool {
	if !strings.HasPrefix(expr, "(") || !strings.HasSuffix(expr, ")") {
		return false
	}
	depth := 0
	for i := 0; i < len(expr); i++ {
		if expr[i] == '(' {
			depth++
		}
		if expr[i] == ')' {
			depth--
		}
		if depth == 0 && i < len(expr)-1 {
			return false
		}
	}
	return depth == 0
}

func unwrapOuterParens(expr string) string {
	current := strings.TrimSpace(expr)
	for hasFullOuterParens(current) {
		current = strings.TrimSpace(current[1 : len(current)-1])
	}
	return current
}

// splitRequestRules 对应前端 splitBillingExprAndRequestRules，只返回请求规则部分。
func splitRequestRules(expr string) (billing string, rules string) {
	version, body := expressionVersion(expr)
	if version == 1 && strings.HasPrefix(strings.TrimSpace(expr), "v1:") {
		b, r := splitRequestRules(body)
		if r != "" {
			return "v1:" + b, r
		}
		return expr, ""
	}
	if version == 2 {
		legacy, ok := legacyExpressionView(expr)
		if !ok {
			return expr, ""
		}
		b, r := splitRequestRules(legacy)
		if r == "" {
			return expr, ""
		}
		return toAmountExpression(b), r
	}
	trimmed := strings.TrimSpace(expr)
	if trimmed == "" {
		return "", ""
	}
	parts := splitTopLevel(trimmed, " * ")
	if len(parts) <= 1 {
		return trimmed, ""
	}
	var ruleParts, baseParts []string
	for _, part := range parts {
		if parsed, ok := tryParseRequestRuleExpr(part); ok && len(parsed) > 0 {
			ruleParts = append(ruleParts, part)
		} else {
			baseParts = append(baseParts, part)
		}
	}
	if len(ruleParts) == 0 || len(baseParts) != 1 {
		return trimmed, ""
	}
	return unwrapOuterParens(baseParts[0]), strings.Join(ruleParts, " * ")
}

// ---------------------------------------------------------------------------
// time-pricing.ts：日志时刻生效的分时倍率
// ---------------------------------------------------------------------------

type zonedTimeParts struct {
	hour, minute, weekday, month, day int
}

func zonedParts(now time.Time, timezone string) (zonedTimeParts, bool) {
	loc, err := time.LoadLocation(timezone)
	if err != nil || timezone == "" {
		return zonedTimeParts{}, false
	}
	t := now.In(loc)
	return zonedTimeParts{hour: t.Hour(), minute: t.Minute(), weekday: int(t.Weekday()), month: int(t.Month()), day: t.Day()}, true
}

func (p zonedTimeParts) value(fn string) float64 {
	switch fn {
	case "hour":
		return float64(p.hour)
	case "minute":
		return float64(p.minute)
	case "weekday":
		return float64(p.weekday)
	case "month":
		return float64(p.month)
	case "day":
		return float64(p.day)
	}
	return math.NaN()
}

func matchesTimeCondition(value float64, c requestCondition) bool {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return false
	}
	expected, _ := jsNumber(c.value)
	switch c.mode {
	case matchEq:
		return value == expected
	case matchGt:
		return value > expected
	case matchGte:
		return value >= expected
	case matchLt:
		return value < expected
	case matchLte:
		return value <= expected
	case matchRange:
		start, _ := jsNumber(c.rangeStart)
		end, _ := jsNumber(c.rangeEnd)
		op := c.rangeOperator
		if op == "" {
			op = "||"
			if start <= end {
				op = "&&"
			}
		}
		if op == "&&" {
			return value >= start && value < end
		}
		return value >= start || value < end
	}
	return false
}

// timeMultiplierAt 返回表达式在 now 时刻生效的分时倍率；没有分时规则时 ok=false。
func timeMultiplierAt(expr string, now time.Time) (float64, bool) {
	_, rules := splitRequestRules(expr)
	if hasNonCanonicalTimeRange(rules) {
		return 0, false
	}
	parsed, _ := tryParseRequestRuleExpr(rules)
	var timeGroups []requestRuleGroup
	for _, g := range parsed {
		all := len(g.conditions) > 0
		for _, c := range g.conditions {
			if c.source != "time" {
				all = false
				break
			}
		}
		if all {
			timeGroups = append(timeGroups, g)
		}
	}
	if len(timeGroups) == 0 {
		return 0, false
	}
	cache := map[string]*zonedTimeParts{}
	multiplier := 1.0
	for _, g := range timeGroups {
		matched := true
		for _, c := range g.conditions {
			parts, seen := cache[c.timezone]
			if !seen {
				if p, ok := zonedParts(now, c.timezone); ok {
					parts = &p
				}
				cache[c.timezone] = parts
			}
			if parts == nil || !matchesTimeCondition(parts.value(c.timeFunc), c) {
				matched = false
				break
			}
		}
		if !matched {
			continue
		}
		if m, ok := jsNumber(g.multiplier); ok && !math.IsNaN(m) && !math.IsInf(m, 0) {
			multiplier *= m
		}
	}
	return multiplier, true
}
