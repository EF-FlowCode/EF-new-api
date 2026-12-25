package controller

import (
	"eflow.local/new-api/common"
	"eflow.local/new-api/model"
	"eflow.local/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
	"net/http"
)

// Preserve the compatible response shape, but use only the key's own counters
// unless the owner has granted this particular key access to the wallet.
func billingQuota(c *gin.Context) (int, int, bool) {
	raw, _ := c.Get("usage_token")
	token, ok := raw.(*model.Token)
	if !ok || token == nil || token.UserId != c.GetInt("id") || token.Id != c.GetInt("token_id") {
		c.AbortWithStatus(http.StatusForbidden)
		return 0, 0, false
	}
	if !token.AllowUserQuotaQuery {
		return token.RemainQuota, token.UsedQuota, true
	}
	remaining, err := model.GetSettledUserQuota(token.UserId)
	if err != nil {
		c.AbortWithStatus(http.StatusServiceUnavailable)
		return 0, 0, false
	}
	used, err := model.GetUserUsedQuota(token.UserId)
	if err != nil {
		c.AbortWithStatus(http.StatusServiceUnavailable)
		return 0, 0, false
	}
	return remaining, used, true
}

func GetSubscription(c *gin.Context) {
	remainQuota, usedQuota, ok := billingQuota(c)
	if !ok {
		return
	}
	quota := remainQuota + usedQuota
	amount := float64(quota)
	quotaPerUnit := common.GetQuotaPerUnit()
	epayConfig := operation_setting.GetEpayConfig()
	// OpenAI 兼容接口中的 *_USD 字段含义保持“额度单位”对应值：
	// 我们将其解释为以“站点展示类型”为准：
	// - USD: 直接除以 QuotaPerUnit
	// - CNY: 先转 USD 再乘汇率
	// - TOKENS: 直接使用 tokens 数量
	switch operation_setting.GetQuotaDisplayType() {
	case operation_setting.QuotaDisplayTypeCNY:
		amount = amount / quotaPerUnit * epayConfig.USDExchangeRate
	case operation_setting.QuotaDisplayTypeTokens:
		// amount 保持 tokens 数值
	default:
		amount = amount / quotaPerUnit
	}
	subscription := OpenAISubscriptionResponse{
		Object:             "billing_subscription",
		HasPaymentMethod:   true,
		SoftLimitUSD:       amount,
		HardLimitUSD:       amount,
		SystemHardLimitUSD: amount,
		AccessUntil:        0,
	}
	c.JSON(200, subscription)
	return
}

func GetUsage(c *gin.Context) {
	_, quota, ok := billingQuota(c)
	if !ok {
		return
	}
	amount := float64(quota)
	quotaPerUnit := common.GetQuotaPerUnit()
	epayConfig := operation_setting.GetEpayConfig()
	switch operation_setting.GetQuotaDisplayType() {
	case operation_setting.QuotaDisplayTypeCNY:
		amount = amount / quotaPerUnit * epayConfig.USDExchangeRate
	case operation_setting.QuotaDisplayTypeTokens:
		// tokens 保持原值
	default:
		amount = amount / quotaPerUnit
	}
	usage := OpenAIUsageResponse{
		Object:     "list",
		TotalUsage: amount * 100,
	}
	c.JSON(200, usage)
	return
}
