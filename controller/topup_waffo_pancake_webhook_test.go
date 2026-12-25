package controller

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"eflow.local/new-api/common"
	"eflow.local/new-api/model"
	"eflow.local/new-api/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// eflow: 查单遇到数据库错误要让 Pancake 重投；订单不存在、买家或金额不符仍回 200（参考上游 e608ed091）。
func TestWaffoPancakeOrderLookupRetry(t *testing.T) {
	db := openTokenControllerTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.User{}, &model.TopUp{}, &model.Log{}))
	user := model.User{Username: "pancake-retry", Quota: 7}
	require.NoError(t, db.Create(&user).Error)
	const tradeNo, storeID = "WAFFO_PANCAKE-retry", "STO_test"
	require.NoError(t, (&model.TopUp{
		UserId: user.Id, TradeNo: tradeNo, Amount: 1, Money: 2, Status: common.TopUpStatusPending,
		PaymentProvider: model.PaymentProviderWaffoPancake, PaymentMethod: model.PaymentMethodWaffoPancake,
	}).Insert())

	buyer := service.WaffoPancakeBuyerIdentityFromUserID(user.Id)
	deliver := func(tradeNo, identity, amount string) int {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
		handleWaffoPancakeOrderCompleted(c, &service.WaffoPancakeWebhookEvent{
			StoreID: storeID,
			Data: service.WaffoPancakeWebhookData{
				OrderMerchantExternalID: tradeNo, MerchantProvidedBuyerIdentity: identity, Currency: "USD", Amount: amount,
			},
		}, storeID)
		return w.Code
	}
	requireState := func(status string, quota int) {
		t.Helper()
		var topUp model.TopUp
		require.NoError(t, db.Where("trade_no = ?", tradeNo).First(&topUp).Error)
		require.Equal(t, status, topUp.Status)
		require.NoError(t, db.First(&user, user.Id).Error)
		require.Equal(t, quota, user.Quota)
	}

	require.Equal(t, http.StatusOK, deliver(tradeNo+"-missing", buyer, "2.00"))
	require.Equal(t, http.StatusOK, deliver(tradeNo, "wrong-buyer", "2.00"))
	require.Equal(t, http.StatusOK, deliver(tradeNo, buyer, "1.00"))
	requireState(common.TopUpStatusPending, 7)

	// 第 1 次查询在解析订单时，第 2 次在加锁后核对金额时，两处失败都要能重试。
	for _, failAt := range []int{1, 2} {
		const hook = "test:pancake_lookup_timeout"
		queries := 0
		require.NoError(t, db.Callback().Query().Before("gorm:query").Register(hook, func(tx *gorm.DB) {
			if queries++; queries == failAt {
				_ = tx.AddError(context.DeadlineExceeded)
			}
		}))
		status := deliver(tradeNo, buyer, "2.00")
		require.NoError(t, db.Callback().Query().Remove(hook))
		require.Equal(t, http.StatusServiceUnavailable, status, "query %d", failAt)
		requireState(common.TopUpStatusPending, 7)
	}

	for range 2 { // 重投入账且只入账一次
		require.Equal(t, http.StatusOK, deliver(tradeNo, buyer, "2.00"))
		requireState(common.TopUpStatusSuccess, 7+int(common.GetQuotaPerUnit()))
	}
}
