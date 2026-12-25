package billingexpr

import (
	"crypto/sha256"
	"fmt"

	"eflow.local/new-api/common"
	"eflow.local/new-api/pkg/jsplugin"
)

type RequestInput struct {
	Headers     map[string]string
	Body        []byte
	Usage       map[string]any
	UsageSchema map[string]jsplugin.UsageFieldSchema
}

// TokenParams holds all token dimensions passed into an Expr evaluation.
// Fields beyond P and C are optional — when absent they default to 0,
// which means cache-unaware expressions keep working unchanged.
type TokenParams struct {
	P     float64 // prompt tokens (text) — auto-excludes sub-categories priced separately
	C     float64 // completion tokens (text) — auto-excludes sub-categories priced separately
	Len   float64 // total input context length for tier conditions (non-Claude: raw prompt_tokens; Claude: text + cache read + cache creation)
	CR    float64 // cache read (hit) tokens
	CC    float64 // cache creation tokens (5-min TTL for Claude, generic for others)
	CC1h  float64 // cache creation tokens — 1-hour TTL (Claude only)
	CC12h float64 // cache creation tokens — 12-hour TTL (OpenAI only); split from CC only when the expression prices cc12h
	Img   float64 // image input tokens
	ImgCR float64 // image cache read tokens, separated only when the expression prices img_cr
	ImgO  float64 // image output tokens
	AI    float64 // audio input tokens
	AO    float64 // audio output tokens
}

// TraceResult holds side-channel info captured by the tier() function
// during Expr execution. This replaces the old Breakdown mechanism —
// the Expr itself is the single source of truth for billing logic.
type TraceResult struct {
	MatchedTier string  `json:"matched_tier"`
	Cost        float64 `json:"cost"`
}

// BillingSnapshot captures the billing rule state frozen at pre-consume time.
// It is fully serializable and contains no compiled program pointers.
type BillingSnapshot struct {
	PriceSource               string  `json:"price_source,omitempty"`
	PriceModel                string  `json:"price_model,omitempty"`
	PricePlugin               string  `json:"price_plugin,omitempty"`
	BillingMode               string  `json:"billing_mode"`
	ModelName                 string  `json:"model_name"`
	ExprString                string  `json:"expr_string"`
	ExprHash                  string  `json:"expr_hash"`
	GroupRatio                float64 `json:"group_ratio"`
	EstimatedPromptTokens     int     `json:"estimated_prompt_tokens"`
	EstimatedCompletionTokens int     `json:"estimated_completion_tokens"`
	EstimatedQuotaBeforeGroup float64 `json:"estimated_quota_before_group"`
	EstimatedQuotaAfterGroup  int     `json:"estimated_quota_after_group"`
	EstimatedTier             string  `json:"estimated_tier"`
	QuotaPerUnit              float64 `json:"quota_per_unit"`
	ExprVersion               int     `json:"expr_version"`
	// eflow: reservation target when the client set no max_tokens: the same
	// expression evaluated with the default output token count. Zero when it
	// does not apply. Only a best-effort reservation is made against it; the
	// Estimated* fields keep their meaning and remain what a request must cover.
	ReserveQuotaBeforeGroup float64 `json:"reserve_quota_before_group,omitempty"`
	ReserveQuotaAfterGroup  int     `json:"reserve_quota_after_group,omitempty"`
}

// TieredResult holds everything needed after running tiered settlement.
type TieredResult struct {
	ActualQuotaBeforeGroup float64            `json:"actual_quota_before_group"`
	ActualQuotaAfterGroup  int                `json:"actual_quota_after_group"`
	MatchedTier            string             `json:"matched_tier"`
	CrossedTier            bool               `json:"crossed_tier"`
	Clamp                  *common.QuotaClamp `json:"-"`
	// eflow: 计费明细用（billing_breakdown）：tier() 收到的档位金额（表达式单位）与
	// 表达式最终输出。两者之比就是作用在档位外的请求规则 / 分时倍率。
	TierCost   float64 `json:"-"`
	ExprOutput float64 `json:"-"`
}

// ExprHashString returns the SHA-256 hex digest of an expression string.
func ExprHashString(expr string) string {
	h := sha256.Sum256([]byte(expr))
	return fmt.Sprintf("%x", h)
}
