package model

import (
	"errors"
	"testing"

	"eflow.local/new-api/common"
	"github.com/alicebob/miniredis/v2"
	"github.com/go-redis/redis/v8"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestSetUserQuotaInvalidatesCachedBalance(t *testing.T) {
	useModelIntegrationTestDB(t, &User{})
	server := miniredis.RunT(t)
	oldRDB := common.RDB
	common.RDB, common.RedisEnabled = redis.NewClient(&redis.Options{Addr: server.Addr()}), true
	t.Cleanup(func() { _ = common.RDB.Close(); common.RDB = oldRDB })
	user := User{Username: "set-quota", Password: "password", Quota: 0}
	require.NoError(t, DB.Create(&user).Error)
	cached, err := GetUserCache(user.Id)
	require.NoError(t, err)
	require.Zero(t, cached.Quota)

	previous, applied, err := SetUserQuota(user.Id, 100)
	require.NoError(t, err)
	require.True(t, applied)
	require.Zero(t, previous)
	reserved, err := TryReserveUserQuota(user.Id, 25)
	require.NoError(t, err)
	require.True(t, reserved, "the next request must use the new balance immediately")
	cached, err = GetUserCache(user.Id)
	require.NoError(t, err)
	require.Equal(t, 75, cached.Quota)
	require.NoError(t, DB.First(&user, user.Id).Error)
	require.Equal(t, 75, user.Quota)

	previous, applied, err = SetUserQuota(user.Id, 0)
	require.NoError(t, err)
	require.True(t, applied)
	require.Equal(t, 75, previous)
	reserved, err = TryReserveUserQuota(user.Id, 1)
	require.NoError(t, err)
	require.False(t, reserved, "lowering the balance must also invalidate the snapshot")
	_, applied, err = SetUserQuota(user.Id, 0)
	require.NoError(t, err, "setting an unchanged balance still succeeds")
	require.True(t, applied)
}

func TestSetUserQuotaReportsDatabaseAndCacheFailures(t *testing.T) {
	useModelIntegrationTestDB(t, &User{})
	server := miniredis.RunT(t)
	oldRDB := common.RDB
	common.RDB, common.RedisEnabled = redis.NewClient(&redis.Options{Addr: server.Addr()}), true
	t.Cleanup(func() { _ = common.RDB.Close(); common.RDB = oldRDB })
	user := User{Username: "set-quota-failure", Password: "password", Quota: 10}
	require.NoError(t, DB.Create(&user).Error)
	_, err := GetUserCache(user.Id)
	require.NoError(t, err)

	forced := errors.New("forced quota write failure")
	require.NoError(t, DB.Callback().Update().Before("gorm:update").Register("test:set_quota_failure", func(tx *gorm.DB) { tx.AddError(forced) }))
	_, applied, err := SetUserQuota(user.Id, 20)
	require.ErrorIs(t, err, forced)
	require.False(t, applied)
	require.NoError(t, DB.Callback().Update().Remove("test:set_quota_failure"))
	cached, err := GetUserCache(user.Id)
	require.NoError(t, err)
	require.Equal(t, 10, cached.Quota)
	require.NoError(t, DB.First(&user, user.Id).Error)
	require.Equal(t, 10, user.Quota)

	server.SetError("ERR forced cache failure")
	previous, applied, err := SetUserQuota(user.Id, 20)
	require.ErrorContains(t, err, "The quota was saved, but the balance cache could not be cleared")
	require.True(t, applied, "a committed write must still be audited")
	require.Equal(t, 10, previous)
	require.NoError(t, DB.First(&user, user.Id).Error)
	require.Equal(t, 20, user.Quota)
	server.SetError("")
	_, applied, err = SetUserQuota(user.Id, 20)
	require.NoError(t, err)
	require.True(t, applied)
	cached, err = GetUserCache(user.Id)
	require.NoError(t, err)
	require.Equal(t, 20, cached.Quota)

	_, applied, err = SetUserQuota(user.Id+1000, 30)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
	require.False(t, applied)
}
