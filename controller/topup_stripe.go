package controller

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"eflow.local/new-api/common"
	"eflow.local/new-api/logger"
	"eflow.local/new-api/model"
	"eflow.local/new-api/service"
	"eflow.local/new-api/setting"
	"eflow.local/new-api/setting/operation_setting"

	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"github.com/stripe/stripe-go/v81"
	stripeclient "github.com/stripe/stripe-go/v81/client"
	"github.com/stripe/stripe-go/v81/webhook"
)

var stripeAdaptor = &StripeAdaptor{}

// StripePayRequest represents a payment request for Stripe checkout.
type StripePayRequest struct {
	// Amount is the quantity of units to purchase.
	Amount int64 `json:"amount"`
	// PaymentMethod specifies the payment method (e.g., "stripe").
	PaymentMethod string `json:"payment_method"`
	// SuccessURL is the optional custom URL to redirect after successful payment.
	// If empty, defaults to the server's console log page.
	SuccessURL string `json:"success_url,omitempty"`
	// CancelURL is the optional custom URL to redirect when payment is canceled.
	// If empty, defaults to the server's console topup page.
	CancelURL string `json:"cancel_url,omitempty"`
}

type StripeAdaptor struct {
}

func (*StripeAdaptor) RequestAmount(c *gin.Context, req *StripePayRequest) {
	stripeConfig := setting.GetStripeConfig()
	generalConfig := operation_setting.GetGeneralSetting()
	quotaPerUnit := common.GetQuotaPerUnit()
	minTopUp := getStripeMinTopup(stripeConfig, generalConfig.QuotaDisplayType, quotaPerUnit)
	if req.Amount < minTopUp {
		paymentError(c, common.NewMessage("Top-up amount cannot be less than {{min}}", map[string]any{"min": minTopUp}))
		return
	}
	if req.Amount > 10000 {
		paymentError(c, common.NewMessage("Top-up amount cannot exceed {{max}}", map[string]any{"max": 10000}))
		return
	}
	id := c.GetInt("id")
	if rejectInvalidCreditedQuota(c, id, getStripeCreditedQuota(req.Amount, quotaPerUnit)) {
		return
	}
	payMoney := getStripePayMoney(stripeConfig, generalConfig, float64(req.Amount), quotaPerUnit)
	if payMoney <= 0.01 {
		paymentError(c, common.NewMessage("Payment amount is too low"))
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "success", "data": strconv.FormatFloat(payMoney, 'f', 2, 64)})
}

func (*StripeAdaptor) RequestPay(c *gin.Context, req *StripePayRequest) {
	stripeConfig := setting.GetStripeConfig()
	if !isStripeTopUpEnabledWithConfig(stripeConfig) {
		paymentError(c, common.NewMessage("The current payment method is not enabled"))
		return
	}
	generalConfig := operation_setting.GetGeneralSetting()
	quotaPerUnit := common.GetQuotaPerUnit()
	if req.PaymentMethod != model.PaymentMethodStripe {
		paymentError(c, common.NewMessage("Unsupported payment channel"))
		return
	}
	minTopUp := getStripeMinTopup(stripeConfig, generalConfig.QuotaDisplayType, quotaPerUnit)
	if req.Amount < minTopUp {
		common.ApiErrorStatus(c, http.StatusOK, common.NewMessage("Top-up amount cannot be less than {{min}}", map[string]any{"min": minTopUp}), gin.H{"data": 10})
		return
	}
	if req.Amount > 10000 {
		common.ApiErrorStatus(c, http.StatusOK, common.NewMessage("Top-up amount cannot exceed {{max}}", map[string]any{"max": 10000}), gin.H{"data": 10})
		return
	}

	if req.SuccessURL != "" && common.ValidateRedirectURL(req.SuccessURL) != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Payment success redirect URL is not in the trusted domain list"), gin.H{"data": ""})
		return
	}

	if req.CancelURL != "" && common.ValidateRedirectURL(req.CancelURL) != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Payment cancel redirect URL is not in the trusted domain list"), gin.H{"data": ""})
		return
	}

	id := c.GetInt("id")
	user, err := model.GetUserById(id, false)
	if err != nil || user == nil {
		paymentError(c, common.NewMessage("User does not exist"))
		return
	}
	// Money records what Stripe actually charges (PriceID x quantity); the
	// credit is quantity x QuotaPerUnit, the same basis as Epay.
	chargedMoney := getStripePayMoney(stripeConfig, generalConfig, float64(req.Amount), quotaPerUnit)
	if rejectInvalidCreditedQuota(c, id, getStripeCreditedQuota(req.Amount, quotaPerUnit)) {
		return
	}

	checkout, err := createStripeCheckout(stripeConfig, user.StripeCustomer, user.Email, req.Amount, req.SuccessURL, req.CancelURL)
	if err != nil || checkout == nil || checkout.URL == "" {
		logger.LogError(c.Request.Context(), fmt.Sprintf("Stripe checkout creation failed user_id=%d", id))
		paymentError(c, common.NewMessage("Failed to start payment"))
		return
	}
	referenceId := stripeTradeNo(checkout.ID, string(checkout.Currency), checkout.AmountSubtotal)
	if referenceId == "" {
		paymentError(c, common.NewMessage("Failed to start payment"))
		return
	}
	topUp := &model.TopUp{
		UserId:          id,
		Amount:          req.Amount,
		Money:           chargedMoney,
		TradeNo:         referenceId,
		PaymentMethod:   model.PaymentMethodStripe,
		PaymentProvider: model.PaymentProviderStripe,
		CreateTime:      time.Now().Unix(),
		Status:          common.TopUpStatusPending,
	}
	err = topUp.Insert()
	if err != nil {
		logger.LogError(c.Request.Context(), common.LogText("Stripe failed to create top-up order user_id=%d trade_no=%s amount=%d error=%q", id, referenceId, req.Amount, err.Error()))
		paymentError(c, common.NewMessage("Failed to create order"))
		return
	}
	logger.LogInfo(c.Request.Context(), common.LogText("Stripe top-up order created user_id=%d trade_no=%s amount=%d money=%.2f", id, referenceId, req.Amount, chargedMoney))
	c.JSON(http.StatusOK, gin.H{
		"message": "success",
		"data": gin.H{
			"pay_link": checkout.URL,
		},
	})
}

func RequestStripeAmount(c *gin.Context) {
	var req StripePayRequest
	err := c.ShouldBindJSON(&req)
	if err != nil {
		paymentError(c, common.NewMessage("Invalid parameters"))
		return
	}
	stripeAdaptor.RequestAmount(c, &req)
}

func RequestStripePay(c *gin.Context) {
	var req StripePayRequest
	err := c.ShouldBindJSON(&req)
	if err != nil {
		paymentError(c, common.NewMessage("Invalid parameters"))
		return
	}
	stripeAdaptor.RequestPay(c, &req)
}

func StripeWebhook(c *gin.Context) {
	ctx := c.Request.Context()
	stripeConfig := setting.GetStripeConfig()
	if !isStripeWebhookEnabledWithConfig(stripeConfig) {
		logger.LogWarn(ctx, fmt.Sprintf("Stripe webhook 被拒绝 reason=webhook_disabled path=%q client_ip=%s", c.Request.RequestURI, c.ClientIP()))
		c.AbortWithStatus(http.StatusForbidden)
		return
	}

	payload, err := io.ReadAll(c.Request.Body)
	if err != nil {
		logger.LogError(ctx, common.LogText("Stripe webhook failed to read request body path=%q client_ip=%s error=%q", c.Request.RequestURI, c.ClientIP(), err.Error()))
		c.AbortWithStatus(http.StatusServiceUnavailable)
		return
	}

	signature := c.GetHeader("Stripe-Signature")
	event, err := webhook.ConstructEventWithOptions(payload, signature, stripeConfig.WebhookSecret, webhook.ConstructEventOptions{
		IgnoreAPIVersionMismatch: true,
	})

	if err != nil {
		logger.LogWarn(ctx, common.LogText("Stripe webhook signature verification failed path=%q client_ip=%s error=%q", c.Request.RequestURI, c.ClientIP(), err.Error()))
		c.AbortWithStatus(http.StatusBadRequest)
		return
	}

	callerIp := c.ClientIP()
	logger.LogInfo(ctx, common.LogText("Stripe webhook signature verified event_type=%s client_ip=%s path=%q", string(event.Type), callerIp, c.Request.RequestURI))
	switch event.Type {
	case stripe.EventTypeCheckoutSessionCompleted, stripe.EventTypeCheckoutSessionExpired,
		stripe.EventTypeCheckoutSessionAsyncPaymentSucceeded, stripe.EventTypeCheckoutSessionAsyncPaymentFailed:
		if event.Data == nil {
			c.AbortWithStatus(http.StatusBadRequest)
			return
		}
	default:
		c.Status(http.StatusOK)
		return
	}
	tradeNo, err := stripeWebhookOrder(event)
	if err != nil {
		logger.LogError(ctx, fmt.Sprintf("Stripe order lookup failed event_id=%q", event.ID))
		c.AbortWithStatus(http.StatusServiceUnavailable)
		return
	}
	if tradeNo == "" {
		// Unrelated Payment Links, non-payment sessions and malformed historical
		// references cannot be recovered by retrying the same event.
		logger.LogWarn(ctx, fmt.Sprintf("Stripe checkout requires review event_id=%q", event.ID))
		c.Status(http.StatusOK)
		return
	}
	if err := applyStripeCheckout(ctx, event, tradeNo, callerIp); err != nil {
		// A webhook may beat the order insert. Stripe should retry the same
		// signed event after transient storage or settlement failures.
		logger.LogError(ctx, fmt.Sprintf("Stripe checkout not applied event_id=%q event_type=%s trade_no=%s", event.ID, event.Type, tradeNo))
		c.AbortWithStatus(http.StatusServiceUnavailable)
		return
	}
	c.Status(http.StatusOK)
}

func applyStripeCheckout(ctx context.Context, event stripe.Event, tradeNo, callerIP string) error {
	LockOrder(tradeNo)
	defer UnlockOrder(tradeNo)

	switch event.Type {
	case stripe.EventTypeCheckoutSessionCompleted:
		if event.GetObjectValue("status") != "complete" || event.GetObjectValue("payment_status") != "paid" {
			// Delayed methods report their result in a subsequent async event.
			return nil
		}
	case stripe.EventTypeCheckoutSessionAsyncPaymentSucceeded:
		// This event is itself Stripe's confirmation of payment.
	case stripe.EventTypeCheckoutSessionExpired, stripe.EventTypeCheckoutSessionAsyncPaymentFailed:
		target := common.TopUpStatusFailed
		if event.Type == stripe.EventTypeCheckoutSessionExpired {
			if event.GetObjectValue("status") != "expired" {
				return nil
			}
			target = common.TopUpStatusExpired
		}
		err := model.UpdatePendingTopUpStatus(tradeNo, model.PaymentProviderStripe, target)
		if errors.Is(err, model.ErrTopUpStatusInvalid) {
			// Replays and out-of-order failures must never undo a settled order.
			return nil
		}
		return err
	default:
		return nil
	}

	alreadyDone, err := model.Recharge(tradeNo, event.GetObjectValue("customer"), callerIP)
	if err != nil {
		return err
	}
	logger.LogInfo(ctx, fmt.Sprintf("Stripe checkout applied event_id=%q trade_no=%s replay=%t", event.ID, tradeNo, alreadyDone))
	if !alreadyDone {
		service.NotifyTopUpSuccessByTradeNo(tradeNo)
	}
	return nil
}

// Bind the order to the server-created session, in Stripe's own minor units.
// Subtotal is stable across coupons. The local display price is not a currency snapshot.
func stripeTradeNo(id, currency string, subtotal int64) string {
	if !strings.HasPrefix(id, "cs_") || len(id) <= 3 || len(currency) != 3 || subtotal <= 0 {
		return ""
	}
	key := fmt.Sprintf("%s:%s:%d", id, strings.ToLower(currency), subtotal)
	return fmt.Sprintf("stripe_%x", common.Sha256Raw([]byte(key))[:16])
}

// Stripe decodes JSON numbers in Event.Data.Object as float64. Formatting
// Unix seconds with fmt.Sprint would give e.g. "1.8e+09", not an integer.
func stripeInteger(value any) (int64, error) {
	if number, ok := value.(float64); ok {
		value = strconv.FormatFloat(number, 'f', -1, 64)
	}
	return strconv.ParseInt(fmt.Sprint(value), 10, 64)
}

func stripeWebhookOrder(event stripe.Event) (string, error) {
	if event.Data == nil || event.Data.Object == nil {
		return "", nil
	}
	obj := event.Data.Object
	id, _ := obj["id"].(string)
	if obj["object"] != "checkout.session" || obj["mode"] != "payment" || obj["payment_link"] != nil {
		return "", nil
	}
	currency, _ := obj["currency"].(string)
	subtotal, err := stripeInteger(obj["amount_subtotal"])
	if err != nil {
		return "", nil
	}
	key := stripeTradeNo(id, currency, subtotal)
	if key == "" {
		return "", nil
	}
	if obj["client_reference_id"] == nil || obj["client_reference_id"] == "" {
		return key, nil
	}
	// Older API-created sessions alone carry ref_<sha1>. A Payment Link can
	// accept an arbitrary reference from its payer and is never an old order.
	ref, _ := obj["client_reference_id"].(string)
	if !strings.HasPrefix(ref, "ref_") || len(ref) != 44 || strings.Trim(ref[4:], "0123456789abcdef") != "" {
		return "", nil
	}
	created, err := stripeInteger(obj["created"])
	if err != nil || created <= 0 {
		return "", nil
	}
	var old model.TopUp
	result := model.DB.Where("trade_no = ? AND payment_provider = ? AND payment_method = ?", ref, model.PaymentProviderStripe, model.PaymentMethodStripe).Limit(1).Find(&old)
	if result.Error != nil {
		return "", result.Error
	}
	if result.RowsAffected == 0 {
		return "", model.ErrTopUpNotFound
	}
	if old.TradeNo != ref || old.CreateTime < created-300 || old.CreateTime > created+300 {
		return "", nil
	}
	return ref, nil
}

func createStripeCheckout(config setting.StripeConfig, customerId, email string, amount int64, successURL, cancelURL string) (*stripe.CheckoutSession, error) {
	apiSecret, params, err := buildStripeCheckoutRequest(config, "", customerId, email, amount, successURL, cancelURL)
	if err != nil {
		return nil, err
	}
	return stripeclient.New(apiSecret, nil).CheckoutSessions.New(params)
}

func buildStripeCheckoutRequest(config setting.StripeConfig, _ string, customerId string, email string, amount int64, successURL string, cancelURL string) (string, *stripe.CheckoutSessionParams, error) {
	if !strings.HasPrefix(config.APISecret, "sk_") && !strings.HasPrefix(config.APISecret, "rk_") {
		return "", nil, fmt.Errorf("invalid Stripe API key")
	}

	// Use custom URLs if provided, otherwise use defaults
	if successURL == "" {
		successURL = paymentReturnURL()
	}
	if cancelURL == "" {
		cancelURL = paymentReturnURL()
	}

	params := &stripe.CheckoutSessionParams{
		SuccessURL: stripe.String(successURL),
		CancelURL:  stripe.String(cancelURL),
		LineItems: []*stripe.CheckoutSessionLineItemParams{
			{
				Price:    stripe.String(config.PriceID),
				Quantity: stripe.Int64(amount),
			},
		},
		Mode:                stripe.String(string(stripe.CheckoutSessionModePayment)),
		AllowPromotionCodes: stripe.Bool(config.PromotionCodesEnabled),
	}

	if "" == customerId {
		if "" != email {
			params.CustomerEmail = stripe.String(email)
		}

		params.CustomerCreation = stripe.String(string(stripe.CheckoutSessionCustomerCreationAlways))
	} else {
		params.Customer = stripe.String(customerId)
	}

	return config.APISecret, params, nil
}

// Stripe charges the fixed PriceID per unit, so top-up group ratios and
// amount discounts cannot be applied to the payment; the credit is never
// scaled by them either.
func getStripeCreditedQuota(amount int64, quotaPerUnit float64) decimal.Decimal {
	return decimal.NewFromInt(amount).Mul(decimal.NewFromFloat(quotaPerUnit))
}

func getStripePayMoney(
	config setting.StripeConfig,
	generalConfig *operation_setting.GeneralSetting,
	amount float64,
	quotaPerUnit float64,
) float64 {
	if generalConfig.QuotaDisplayType == operation_setting.QuotaDisplayTypeTokens {
		amount = amount / quotaPerUnit
	}
	return amount * config.UnitPrice
}

func getStripeMinTopup(config setting.StripeConfig, quotaDisplayType string, quotaPerUnit float64) int64 {
	minTopup := config.MinTopUp
	if quotaDisplayType == operation_setting.QuotaDisplayTypeTokens {
		minTopup = minTopup * int(quotaPerUnit)
	}
	return int64(minTopup)
}
