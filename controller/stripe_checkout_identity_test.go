package controller

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"eflow.local/new-api/common"
	"eflow.local/new-api/model"
	"eflow.local/new-api/setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/stripe/stripe-go/v81"
)

func TestStripeCheckoutIdentity(t *testing.T) {
	db := openTokenControllerTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.TopUp{}))
	_, params, err := buildStripeCheckoutRequest(setting.StripeConfig{APISecret: "sk_test", PriceID: "price_test"}, "ignored", "", "", 1, "", "")
	require.NoError(t, err)
	require.Nil(t, params.ClientReferenceID)
	obj := map[string]any{"id": "cs_test_123", "object": "checkout.session", "mode": "payment", "created": float64(1800000000), "currency": "usd", "amount_subtotal": float64(900), "amount_total": float64(850)}
	event := stripe.Event{Data: &stripe.EventData{Object: obj}}
	key, err := stripeWebhookOrder(event)
	require.NoError(t, err)
	require.Equal(t, stripeTradeNo("cs_test_123", "usd", 900), key)
	require.NotEmpty(t, key)
	require.NotContains(t, key, "cs_test_123")
	require.NotEqual(t, key, stripeTradeNo("cs_test_123", "eur", 900))
	require.NotEqual(t, key, stripeTradeNo("cs_test_123", "usd", 850))
	require.NotEqual(t, key, stripeTradeNo("cs_test_124", "usd", 900))
	obj["client_reference_id"] = key
	ignored, err := stripeWebhookOrder(event)
	require.NoError(t, err)
	require.Empty(t, ignored)
	legacy := "ref_" + strings.Repeat("1", 40)
	row := model.TopUp{UserId: 1, TradeNo: legacy, CreateTime: 1800000001, PaymentMethod: model.PaymentMethodStripe, PaymentProvider: model.PaymentProviderStripe, Status: common.TopUpStatusPending}
	require.NoError(t, row.Insert())
	obj["client_reference_id"] = legacy
	reference, err := stripeWebhookOrder(event)
	require.NoError(t, err)
	require.Equal(t, legacy, reference)
	for field, val := range map[string]any{"payment_link": "plink_test", "mode": "subscription", "created": float64(1800000601), "id": ""} {
		prev := obj[field]
		obj[field] = val
		ignored, err = stripeWebhookOrder(event)
		require.NoError(t, err)
		require.Empty(t, ignored, field)
		obj[field] = prev
	}
}

func TestStripeWebhookRetriesAndReplays(t *testing.T) {
	confirmPaymentComplianceForTest(t)
	prev := setting.GetStripeConfig()
	t.Cleanup(func() {
		require.NoError(t, setting.UpdateStripeConfig(map[string]string{
			"StripeApiSecret": prev.APISecret, "StripeWebhookSecret": prev.WebhookSecret, "StripePriceId": prev.PriceID,
		}))
	})
	const secret = "whsec_test_fixture"
	require.NoError(t, setting.UpdateStripeConfig(map[string]string{
		"StripeApiSecret": "sk_test_fixture", "StripeWebhookSecret": secret, "StripePriceId": "price_fixture",
	}))
	db := openTokenControllerTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.TopUp{}, &model.User{}, &model.Log{}))
	engine := gin.New()
	engine.POST("/api/stripe/webhook", StripeWebhook)
	obj := map[string]any{
		"id": "cs_test_topup", "object": "checkout.session", "mode": "payment", "payment_status": "paid", "status": "complete",
		"amount_subtotal": 1000, "currency": "usd", "created": 1800000000,
	}
	post := func(typ stripe.EventType) int {
		body, err := common.Marshal(gin.H{"id": "evt_checkout_test", "object": "event", "type": typ, "data": gin.H{"object": obj}})
		require.NoError(t, err)
		timeStamp := time.Now().Unix()
		signature := common.HmacSha256(fmt.Sprintf("%d.%s", timeStamp, body), secret)
		req := httptest.NewRequest(http.MethodPost, "/api/stripe/webhook", bytes.NewReader(body))
		req.Header.Set("Stripe-Signature", fmt.Sprintf("t=%d,v1=%s", timeStamp, signature))
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, req)
		return w.Code
	}
	// Delivery before insertion and a subsequent failed credit must be retried.
	require.Equal(t, http.StatusServiceUnavailable, post(stripe.EventTypeCheckoutSessionCompleted))
	row := model.TopUp{TradeNo: stripeTradeNo("cs_test_topup", "usd", 1000), UserId: 123, Amount: 1, Status: common.TopUpStatusPending,
		PaymentProvider: model.PaymentProviderStripe, PaymentMethod: model.PaymentMethodStripe}
	require.NoError(t, row.Insert())
	require.Equal(t, http.StatusServiceUnavailable, post(stripe.EventTypeCheckoutSessionCompleted))
	require.Equal(t, common.TopUpStatusPending, model.GetTopUpByTradeNo(row.TradeNo).Status)
	user := model.User{Id: 123, Username: "stripe-fixture", AffCode: "stripe-fixture"}
	require.NoError(t, db.Create(&user).Error)
	obj["currency"] = "eur"
	require.Equal(t, http.StatusServiceUnavailable, post(stripe.EventTypeCheckoutSessionCompleted))
	obj["currency"] = "usd"
	obj["payment_status"] = "unpaid"
	require.Equal(t, http.StatusOK, post(stripe.EventTypeCheckoutSessionCompleted))
	require.Equal(t, common.TopUpStatusPending, model.GetTopUpByTradeNo(row.TradeNo).Status)
	obj["payment_status"] = "paid"
	require.Equal(t, http.StatusOK, post(stripe.EventTypeCheckoutSessionAsyncPaymentSucceeded))
	require.Equal(t, http.StatusOK, post(stripe.EventTypeCheckoutSessionCompleted))
	require.Equal(t, http.StatusOK, post(stripe.EventTypeCheckoutSessionAsyncPaymentFailed))
	require.Equal(t, common.TopUpStatusSuccess, model.GetTopUpByTradeNo(row.TradeNo).Status)
	require.NoError(t, db.First(&user, user.Id).Error)
	require.Equal(t, int(common.GetQuotaPerUnit()), user.Quota)

	obj["client_reference_id"] = "ref_" + strings.Repeat("c", 40)
	obj["status"] = "expired"
	require.Equal(t, http.StatusServiceUnavailable, post(stripe.EventTypeCheckoutSessionExpired))
	row.Id = 0
	row.TradeNo = obj["client_reference_id"].(string)
	row.CreateTime = 1800000001
	require.NoError(t, row.Insert())
	require.Equal(t, http.StatusOK, post(stripe.EventTypeCheckoutSessionExpired))
	require.Equal(t, http.StatusOK, post(stripe.EventTypeCheckoutSessionExpired))
	require.Equal(t, common.TopUpStatusExpired, model.GetTopUpByTradeNo(row.TradeNo).Status)
}
