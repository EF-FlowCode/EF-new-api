package controller

import (
	"math"
	"net/http"

	"eflow.local/new-api/common"
	"eflow.local/new-api/dto"
	"eflow.local/new-api/pkg/billingexpr"
	"eflow.local/new-api/service"
	"eflow.local/new-api/setting/billing_setting"
	"eflow.local/new-api/setting/ratio_setting"
	"github.com/gin-gonic/gin"
)

type pricePreviewRule struct {
	Model      string   `json:"model"`
	Mode       string   `json:"mode"`
	Expression string   `json:"expression"`
	Price      *float64 `json:"price"`
	Ratio      *float64 `json:"ratio"`
	Completion *float64 `json:"completion"`
	Cache      *float64 `json:"cache"`
}

type pricePreviewRequest struct {
	Input  int                `json:"input" binding:"min=0,max=1000000000"`
	Output int                `json:"output" binding:"min=0,max=1000000000"`
	Cached int                `json:"cached" binding:"min=0,max=1000000000"`
	Rules  []pricePreviewRule `json:"rules" binding:"min=1,max=128"`
}

type pricePreviewResult struct {
	Amount *float64 `json:"amount,omitempty"`
	Tier   string   `json:"tier,omitempty"`
	Reason string   `json:"reason,omitempty"`
}

// PreviewModelPrices only evaluates text usage. It never installs draft
// options or calls an upstream, and never applies a group multiplier.
func PreviewModelPrices(c *gin.Context) {
	var request pricePreviewRequest
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4<<20)
	if err := c.ShouldBindJSON(&request); err != nil || request.Cached > request.Input {
		c.AbortWithStatus(http.StatusBadRequest)
		return
	}
	results := make([]pricePreviewResult, len(request.Rules))
	for i, rule := range request.Rules {
		results[i] = previewModelPrice(request, rule)
	}
	common.ApiSuccess(c, results)
}

func previewModelPrice(sample pricePreviewRequest, rule pricePreviewRule) pricePreviewResult {
	invalid := pricePreviewResult{Reason: "invalid"}
	var amount float64
	var tier string
	switch rule.Mode {
	case "missing":
		return pricePreviewResult{Reason: "missing"}
	case "price":
		if rule.Price == nil {
			return invalid
		}
		amount = *rule.Price
	case "ratio":
		if rule.Ratio == nil || *rule.Ratio < 0 || common.GetQuotaPerUnit() <= 0 {
			return invalid
		}
		completion := ratio_setting.GetCompletionRatioInfo(rule.Model)
		if rule.Completion != nil && !completion.Locked {
			completion.Ratio = *rule.Completion
		}
		cache := 1.0
		if rule.Cache != nil {
			cache = *rule.Cache
		}
		if completion.Ratio < 0 || cache < 0 {
			return invalid
		}
		amount = (float64(sample.Input-sample.Cached) + float64(sample.Cached)*cache + float64(sample.Output)*completion.Ratio) * *rule.Ratio / common.GetQuotaPerUnit()
	case "flat_price", "tiered_expr":
		expr := rule.Expression
		if len(expr) == 0 || len(expr) > 65536 || billing_setting.SmokeTestExpr(expr) != nil {
			return invalid
		}
		vars := billingexpr.UsedVars(expr)
		keys, err := billingexpr.UsedUsageKeys(expr)
		if err != nil {
			return invalid
		}
		if len(keys) > 0 || vars["param"] || vars["header"] {
			return pricePreviewResult{Reason: "context"}
		}
		usage := dto.Usage{PromptTokens: sample.Input, CompletionTokens: sample.Output}
		usage.PromptTokensDetails.CachedTokens = sample.Cached
		params := service.BuildTieredTokenParams(&usage, false, vars)
		raw, trace, err := billingexpr.RunExpr(expr, params)
		if err != nil {
			return invalid
		}
		amount = billingexpr.ExpressionAmount(raw, billingexpr.ExprVersion(expr))
		tier = trace.MatchedTier
	default:
		return invalid
	}
	if amount < 0 || math.IsNaN(amount) || math.IsInf(amount, 0) {
		return invalid
	}
	return pricePreviewResult{Amount: &amount, Tier: tier}
}
