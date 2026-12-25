package model

import (
	"testing"

	"eflow.local/new-api/common"
	"eflow.local/new-api/internal/testdb"
	"github.com/stretchr/testify/require"
)

func TestWalletQuotaWarningRearmsOnCredit(t *testing.T) {
	db := testdb.OpenMySQL8(t, &User{})
	oldDB, oldRedis := DB, common.RedisEnabled
	DB, common.RedisEnabled = db, false
	defer func() { DB, common.RedisEnabled = oldDB, oldRedis }()
	user := User{Username: "warn", Quota: 89, Setting: `{"quota_warning_threshold":100}`}
	require.NoError(t, db.Create(&user).Error)
	key := WalletQuotaWarnedKey(user.Id)
	defer ReleaseQuotaWarning(key)
	require.True(t, ClaimQuotaWarning(key, true))
	require.NoError(t, IncreaseUserQuota(user.Id, 10, true))
	require.False(t, ClaimQuotaWarning(key, true))
	require.NoError(t, IncreaseUserQuota(user.Id, 1, true))
	require.NoError(t, DecreaseUserQuota(user.Id, 3, true))
	balance, err := GetSettledUserQuota(user.Id)
	require.NoError(t, err)
	require.Equal(t, 97, balance)
	require.True(t, ClaimQuotaWarning(key, balance < 100))
	require.False(t, ClaimQuotaWarning(key, true))
	addNewRecord(BatchUpdateTypeUserQuota, user.Id, -10)
	defer addNewRecord(BatchUpdateTypeUserQuota, user.Id, 10)
	balance, err = GetSettledUserQuota(user.Id)
	require.NoError(t, err)
	require.Equal(t, 87, balance)
}
