package service

import (
	"fmt"

	"eflow.local/new-api/model"
)

const quotaWarnedTTL = model.QuotaWarnedTTL

func walletQuotaWarnedKey(userID int) string { return model.WalletQuotaWarnedKey(userID) }

func tokenQuotaWarnedKey(tokenID int) string {
	return fmt.Sprintf("quota_warned:token:%d", tokenID)
}

func claimQuotaWarning(key string, below bool) bool {
	return model.ClaimQuotaWarning(key, below)
}

func releaseQuotaWarning(key string) { model.ReleaseQuotaWarning(key) }
