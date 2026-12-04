package controller

import (
	"testing"

	"eflow.local/new-api/setting"
	"eflow.local/new-api/setting/system_setting"
	"github.com/stretchr/testify/require"
)

func setServerAddressForTest(t *testing.T, address string) {
	t.Helper()
	before := system_setting.GetServerAddress()
	t.Cleanup(func() {
		_ = system_setting.UpdateServerSettings(map[string]string{"ServerAddress": before})
	})
	require.NoError(t, system_setting.UpdateServerSettings(map[string]string{"ServerAddress": address}))
}

func TestPaymentReturnURLLandsOnTopupHistory(t *testing.T) {
	setServerAddressForTest(t, "https://a.example/")

	require.Equal(t, "https://a.example/topup-history", paymentReturnURL())
}

func TestPaymentReturnURLStripeDefaults(t *testing.T) {
	setServerAddressForTest(t, "https://a.example")
	config := setting.StripeConfig{APISecret: "sk_test", PriceID: "price_test"}

	_, params, err := buildStripeCheckoutRequest(config, "reference", "", "buyer@example.com", 1, "", "")
	require.NoError(t, err)
	require.Equal(t, "https://a.example/topup-history", *params.SuccessURL)
	require.Equal(t, "https://a.example/topup-history", *params.CancelURL)

	_, params, err = buildStripeCheckoutRequest(
		config, "reference", "", "buyer@example.com", 1,
		"https://app.example.com/success", "https://app.example.com/cancel",
	)
	require.NoError(t, err)
	require.Equal(t, "https://app.example.com/success", *params.SuccessURL)
	require.Equal(t, "https://app.example.com/cancel", *params.CancelURL)
}
