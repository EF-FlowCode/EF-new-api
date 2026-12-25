package controller

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"eflow.local/new-api/common"
	"eflow.local/new-api/middleware"
	"eflow.local/new-api/model"
	"eflow.local/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestTokenUsageWalletPermission(t *testing.T) {
	db := setupTokenControllerTestDB(t)
	seedTokenUser(t, db, 53, "default", nil)
	require.NoError(t, db.Model(&model.User{}).Where("id = ?", 53).Updates(map[string]any{"quota": 3456, "status": common.UserStatusEnabled}).Error)
	token := seedToken(t, db, 53, "wallet", "walletkey")
	other := seedToken(t, db, 53, "other", "otherkey")
	router := gin.New()
	router.GET("/api/usage/token/", middleware.TokenUsageAuth(), GetTokenUsage)
	router.GET("/v1/dashboard/billing/subscription", middleware.TokenAuth(), middleware.BillingTokenScope(), GetSubscription)
	router.GET("/v1/dashboard/billing/usage", middleware.TokenAuth(), middleware.BillingTokenScope(), GetUsage)
	channelBalance := func() float64 {
		fetch := func(path string, target any) {
			w := httptest.NewRecorder()
			r := httptest.NewRequest(http.MethodGet, "/v1/dashboard/billing/"+path, nil)
			r.Header.Set("Authorization", "Bearer sk-"+token.Key)
			router.ServeHTTP(w, r)
			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), target))
		}
		var subscription OpenAISubscriptionResponse
		var usage OpenAIUsageResponse
		fetch("subscription", &subscription)
		fetch("usage", &usage)
		balance := subscription.HardLimitUSD - usage.TotalUsage/100
		switch operation_setting.GetQuotaDisplayType() {
		case operation_setting.QuotaDisplayTypeTokens:
			return balance
		case operation_setting.QuotaDisplayTypeCNY:
			balance /= operation_setting.GetEpayConfig().USDExchangeRate
		}
		return balance * common.GetQuotaPerUnit()
	}
	read := func(key string) string {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/api/usage/token/", nil)
		r.Header.Set("Authorization", "Bearer sk-"+key)
		router.ServeHTTP(w, r)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		return w.Body.String()
	}
	require.NotContains(t, read(token.Key), "user_quota")
	require.InDelta(t, 100, channelBalance(), 0.001)
	update := func(owner int, allow any) string {
		body := map[string]any{"id": token.Id, "group": "default", "unlimited_quota": true, "remain_quota": 100, "expired_time": -1, "name": "wallet"}
		if allow != nil {
			body["allow_user_quota_query"] = allow
		}
		c, w := newAuthenticatedContext(t, http.MethodPut, "/api/token/", body, owner)
		UpdateToken(c)
		return w.Body.String()
	}
	require.Contains(t, update(54, true), `"success":false`)
	require.NotContains(t, read(token.Key), "user_quota")
	require.Contains(t, update(53, true), `"success":true`)
	require.Contains(t, read(token.Key), "user_quota")
	require.InDelta(t, 3456, channelBalance(), 0.001)
	require.NotContains(t, read(other.Key), "user_quota")
	require.Contains(t, update(53, nil), `"success":true`)
	require.Contains(t, read(token.Key), "3456")
	require.Contains(t, update(53, false), `"success":true`)
	require.NotContains(t, read(token.Key), "user_quota")
	require.InDelta(t, 100, channelBalance(), 0.001)
}
