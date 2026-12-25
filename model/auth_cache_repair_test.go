package model

import (
	"context"
	"testing"
	"time"

	"eflow.local/new-api/common"
	"github.com/alicebob/miniredis/v2"
	"github.com/go-redis/redis/v8"
	"github.com/stretchr/testify/require"
)

func useAuthCacheTestRedis(t *testing.T) {
	t.Helper()
	server := miniredis.RunT(t)
	oldRedisEnabled, oldRDB := common.RedisEnabled, common.RDB
	common.RDB, common.RedisEnabled = redis.NewClient(&redis.Options{Addr: server.Addr()}), true
	t.Cleanup(func() {
		_ = common.RDB.Close()
		common.RedisEnabled, common.RDB = oldRedisEnabled, oldRDB
	})
}

// 哈希里有无法解析的字段或多余的 DeletedAt 时，回源数据库后必须改写缓存，
// 否则每次请求都会回源；仍是整数的额度计数（可能已原子预扣）不能被快照覆盖。
func TestTokenCacheRepairsUnreadableHash(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name       string
		fields     []any
		wantRemain int
		wantUsed   int
	}{
		{name: "unreadable status keeps counters", fields: []any{"Status", "bogus", "RemainQuota", "77", "UsedQuota", "23"}, wantRemain: 77, wantUsed: 23},
		{name: "unparsable DeletedAt", fields: []any{"DeletedAt", "not-a-time", "RemainQuota", "66"}, wantRemain: 66, wantUsed: 0},
		{name: "valid DeletedAt", fields: []any{"DeletedAt", time.Now().UTC().Format(time.RFC3339)}, wantRemain: 100, wantUsed: 0},
		{name: "non integer counters", fields: []any{"RemainQuota", "1.5", "UsedQuota", "x"}, wantRemain: 100, wantUsed: 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			truncateTables(t)
			useAuthCacheTestRedis(t)

			token := Token{UserId: 1, Key: "repairtoken" + common.GetRandomString(8), Name: "repair", Status: common.TokenStatusEnabled, ExpiredTime: -1, RemainQuota: 100}
			require.NoError(t, DB.Create(&token).Error)
			_, err := GetTokenByKey(token.Key, false)
			require.NoError(t, err)
			cacheKey := getTokenCacheKey(token.Key)
			require.NoError(t, common.RDB.HSet(ctx, cacheKey, tc.fields...).Err())
			_, err = cacheGetTokenByKey(token.Key)
			require.Error(t, err)

			got, err := GetTokenByKey(token.Key, false)
			require.NoError(t, err)
			require.Equal(t, token.Id, got.Id)

			cached, err := cacheGetTokenByKey(token.Key)
			require.NoError(t, err)
			require.Equal(t, common.TokenStatusEnabled, cached.Status)
			require.Equal(t, tc.wantRemain, cached.RemainQuota)
			require.Equal(t, tc.wantUsed, cached.UsedQuota)
			exists, err := common.RDB.HExists(ctx, cacheKey, "DeletedAt").Result()
			require.NoError(t, err)
			require.False(t, exists)
		})
	}
}

func TestTokenCacheHealthyHashKeepsLiveCounters(t *testing.T) {
	truncateTables(t)
	useAuthCacheTestRedis(t)
	ctx := context.Background()

	token := Token{UserId: 1, Key: "healthytoken" + common.GetRandomString(8), Name: "healthy", Status: common.TokenStatusEnabled, ExpiredTime: -1, RemainQuota: 100}
	require.NoError(t, DB.Create(&token).Error)
	_, err := GetTokenByKey(token.Key, false)
	require.NoError(t, err)
	require.NoError(t, common.RDB.HSet(ctx, getTokenCacheKey(token.Key), "RemainQuota", "40", "Name", "cached-name").Err())

	result, err := cacheInitToken(token)
	require.NoError(t, err)
	require.Equal(t, 2, result)
	cached, err := cacheGetTokenByKey(token.Key)
	require.NoError(t, err)
	require.Equal(t, 40, cached.RemainQuota)
	require.Equal(t, "cached-name", cached.Name, "healthy hash must only get its TTL refreshed")
}

func TestTokenCacheWalletGrantRepair(t *testing.T) {
	useAuthCacheTestRedis(t)
	ctx := context.Background()
	token := Token{Id: 311, UserId: 309, Key: "quota-test", Status: common.TokenStatusEnabled, ExpiredTime: -1, RemainQuota: 100, AllowUserQuotaQuery: true}
	_, err := cacheInitToken(token)
	require.NoError(t, err)
	key := getTokenCacheKey(token.Key)
	require.NoError(t, common.RDB.HDel(ctx, key, "AllowUserQuotaQuery").Err())
	require.NoError(t, common.RDB.HSet(ctx, key, "RemainQuota", "43").Err())
	_, err = cacheInitToken(token)
	require.NoError(t, err)
	saved, err := cacheGetTokenByKey(token.Key)
	require.NoError(t, err)
	require.True(t, saved.AllowUserQuotaQuery)
	require.Equal(t, 43, saved.RemainQuota)
}

func TestUserCacheRepairsUnreadableHash(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name      string
		fields    []any
		wantQuota int
	}{
		{name: "unreadable status keeps quota", fields: []any{"Status", "bogus", "Quota", "55"}, wantQuota: 55},
		{name: "non integer quota", fields: []any{"Quota", "2.5"}, wantQuota: 100},
	} {
		t.Run(tc.name, func(t *testing.T) {
			truncateTables(t)
			useAuthCacheTestRedis(t)

			user := User{Username: "cache-repair", Password: "password", AffCode: "crep01", Group: "default", Quota: 100}
			require.NoError(t, DB.Create(&user).Error)
			_, err := GetUserCache(user.Id)
			require.NoError(t, err)
			require.NoError(t, common.RDB.HSet(ctx, getUserCacheKey(user.Id), tc.fields...).Err())
			_, err = cacheGetUserBase(user.Id)
			require.Error(t, err)

			_, err = GetUserCache(user.Id)
			require.NoError(t, err)

			cached, err := cacheGetUserBase(user.Id)
			require.NoError(t, err)
			require.Equal(t, common.UserStatusEnabled, cached.Status)
			require.Equal(t, "default", cached.Group)
			require.Equal(t, tc.wantQuota, cached.Quota)
		})
	}
}
