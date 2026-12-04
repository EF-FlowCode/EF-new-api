package service

import (
	"testing"

	"eflow.local/new-api/setting/system_setting"
)

// 额度提醒里的充值链接不是支付回跳，应该去钱包页而不是充值账单页。
func TestPaymentReturnURLQuotaWarningTopUpLinkStaysOnWallet(t *testing.T) {
	before := system_setting.GetServerAddress()
	t.Cleanup(func() {
		_ = system_setting.UpdateServerSettings(map[string]string{"ServerAddress": before})
	})
	if err := system_setting.UpdateServerSettings(map[string]string{"ServerAddress": "https://a.example/"}); err != nil {
		t.Fatal(err)
	}

	if got := PaymentReturnURL("/console/topup"); got != "https://a.example/wallet" {
		t.Fatalf("quota warning top-up link = %q, want https://a.example/wallet", got)
	}
}
