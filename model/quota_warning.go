package model

import (
	"context"
	"fmt"
	"sync"
	"time"

	"eflow.local/new-api/common"
)

// eflow: quota warnings fire once per crossing. A balance that stays below the
// threshold sends nothing more; rising back above it re-arms the warning.

const QuotaWarnedTTL = 30 * 24 * time.Hour

var quotaWarnedStore sync.Map

func WalletQuotaWarnedKey(userID int) string {
	return fmt.Sprintf("quota_warned:user:%d", userID)
}

// ClaimQuotaWarning reports whether a warning should be sent now. Below the
// threshold only the first caller wins; at or above it the mark is cleared.
func ClaimQuotaWarning(key string, below bool) bool {
	if !below {
		ReleaseQuotaWarning(key)
		return false
	}
	if common.RedisEnabled {
		claimed, err := common.RDB.SetNX(context.Background(), key, 1, QuotaWarnedTTL).Result()
		if err != nil {
			common.SysLog(fmt.Sprintf("quota warning mark %s unavailable: %v", key, err))
			return false
		}
		return claimed
	}
	_, loaded := quotaWarnedStore.LoadOrStore(key, struct{}{})
	return !loaded
}

// ReleaseQuotaWarning clears the mark, re-arming the warning.
func ReleaseQuotaWarning(key string) {
	if common.RedisEnabled {
		if err := common.RDB.Del(context.Background(), key).Err(); err != nil {
			common.SysLog(fmt.Sprintf("failed to clear quota warning mark %s: %v", key, err))
		}
		return
	}
	quotaWarnedStore.Delete(key)
}

// GetSettledUserQuota reads committed funds plus this node's pending batch.
// The Redis counter is updated asynchronously, so it can still show the reserve.
func GetSettledUserQuota(id int) (int, error) {
	quotaFlushMu.RLock()
	defer quotaFlushMu.RUnlock()
	balance, err := GetUserQuota(id, true)
	if err != nil {
		return 0, err
	}
	batchUpdateLocks[BatchUpdateTypeUserQuota].Lock()
	balance += batchUpdateStores[BatchUpdateTypeUserQuota][id]
	batchUpdateLocks[BatchUpdateTypeUserQuota].Unlock()
	return balance, nil
}

// 更新已触发过提醒的账户。余额仍不足时保留标记，避免小额退款引发重复提醒。
func rearmWalletWarning(id int) {
	key := WalletQuotaWarnedKey(id)
	if common.RedisEnabled {
		if common.RDB == nil || common.RDB.Exists(context.Background(), key).Val() == 0 {
			return
		}
	} else if _, marked := quotaWarnedStore.Load(key); !marked {
		return
	}
	var user User
	if DB.Select("setting").First(&user, id).Error != nil {
		return
	}
	threshold := common.GetUserQuotaSettings().QuotaRemindThreshold
	if custom := user.GetSetting().QuotaWarningThreshold; custom != 0 {
		threshold = int(custom)
	}
	if quota, err := GetSettledUserQuota(id); err == nil && quota >= threshold {
		ReleaseQuotaWarning(key)
	}
}
