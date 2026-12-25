package model

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"eflow.local/new-api/common"
)

func getTokenCacheKey(key string) string {
	return fmt.Sprintf("token:%s", common.GenerateHMAC(key))
}

func getTokenCacheFenceKey(key string) string {
	return fmt.Sprintf("token:fence:%s", common.GenerateHMAC(key))
}

func tokenCacheTTLSeconds() int {
	ttl := common.RedisKeyCacheSeconds()
	if ttl <= 0 {
		return 60
	}
	return ttl
}

const tokenCacheFenceSeconds = 10

func invalidateTokenCacheForMutation(key string) error {
	if !common.RedisEnabled || key == "" {
		return nil
	}
	ctx := context.Background()
	err := common.RDB.Set(ctx, getTokenCacheFenceKey(key), 1, time.Duration(tokenCacheFenceSeconds)*time.Second).Err()
	if err != nil {
		return err
	}
	return common.RDB.Del(ctx, getTokenCacheKey(key)).Err()
}

// tokenCacheNeedsRepair 判断已有哈希能否被 cacheGetTokenByKey 读出。读不出（字段无法解析）
// 或带着缓存从不写入的 DeletedAt 时，回源数据库后必须改写，否则每次请求都会回源。
func tokenCacheNeedsRepair(cacheKey string) bool {
	var existing Token
	if err := common.RedisHGetObj(cacheKey, &existing); err != nil {
		return true
	}
	return existing.DeletedAt.Valid
}

// cacheInitToken 发布冷缓存快照；已有哈希中的余额可能已完成原子预扣，健康时仅刷新 TTL。
// 哈希损坏时用数据库快照改写元数据并删除 DeletedAt，仍是整数的额度计数保留不动，
// 已不是整数的计数才用快照替换。fence 存在时拒绝发布变更前读取到的旧快照。
// 返回值：0=被 fence 拦截，1=完成初始化，2=哈希已存在（仅刷新 TTL 或已修复）。
func cacheInitToken(token Token) (int, error) {
	if !common.RedisEnabled {
		return 0, nil
	}
	allowIps := ""
	if token.AllowIps != nil {
		allowIps = *token.AllowIps
	}
	cacheKey := getTokenCacheKey(token.Key)
	repair := tokenCacheNeedsRepair(cacheKey)
	const script = `
if redis.call('EXISTS', KEYS[2]) == 1 then
  return 0
end
local sameToken = tonumber(redis.call('HGET', KEYS[1], 'Id') or '0') == tonumber(ARGV[1])
if sameToken and ARGV[17] ~= 'true'
  and redis.call('HEXISTS', KEYS[1], 'AllowUserQuotaQuery') == 1
  and redis.call('HEXISTS', KEYS[1], 'DeletedAt') == 0
  and redis.call('HEXISTS', KEYS[1], 'RemainQuota') == 1
  and redis.call('HEXISTS', KEYS[1], 'UsedQuota') == 1 then
  redis.call('EXPIRE', KEYS[1], ARGV[16])
  return 2
end
if not sameToken and redis.call('EXISTS', KEYS[1]) == 1 then
  redis.call('DEL', KEYS[1])
end
redis.call('HDEL', KEYS[1], 'DeletedAt')
redis.call('HSET', KEYS[1],
  'Id', ARGV[1], 'UserId', ARGV[2], 'Status', ARGV[3], 'Name', ARGV[4],
  'CreatedTime', ARGV[5], 'ExpiredTime', ARGV[7],
  'UnlimitedQuota', ARGV[8], 'ModelLimitsEnabled', ARGV[9], 'ModelLimits', ARGV[10],
  'AllowIps', ARGV[11], 'Group', ARGV[12], 'CrossGroupRetry', ARGV[13],
  'AllowUserQuotaQuery', ARGV[18])
for _, counter in ipairs({{'AccessedTime', ARGV[6]}, {'RemainQuota', ARGV[14]}, {'UsedQuota', ARGV[15]}}) do
  if not string.match(redis.call('HGET', KEYS[1], counter[1]) or '', '^-?%d+$') then
    redis.call('HSET', KEYS[1], counter[1], counter[2])
  end
end
redis.call('EXPIRE', KEYS[1], ARGV[16])
if sameToken then
  return 2
end
return 1`

	return common.RDB.Eval(context.Background(), script, []string{
		cacheKey, getTokenCacheFenceKey(token.Key),
	}, token.Id, token.UserId, token.Status, token.Name, token.CreatedTime,
		token.AccessedTime, token.ExpiredTime, strconv.FormatBool(token.UnlimitedQuota),
		strconv.FormatBool(token.ModelLimitsEnabled), token.ModelLimits, allowIps,
		token.Group, strconv.FormatBool(token.CrossGroupRetry), token.RemainQuota,
		token.UsedQuota, tokenCacheTTLSeconds(), strconv.FormatBool(repair), strconv.FormatBool(token.AllowUserQuotaQuery)).Int()
}

// CacheGetTokenByKey 从缓存中获取 token，如果缓存中不存在，则从数据库中获取
func cacheGetTokenByKey(key string) (*Token, error) {
	if !common.RedisEnabled {
		return nil, fmt.Errorf("redis is not enabled")
	}
	var token Token
	err := common.RedisHGetObj(getTokenCacheKey(key), &token)
	if err != nil {
		return nil, err
	}
	if token.Id <= 0 {
		return nil, fmt.Errorf("token cache is incomplete")
	}
	if token.DeletedAt.Valid {
		// 缓存从不写入 DeletedAt；出现说明哈希来源不可信，回源数据库并由 cacheInitToken 修复。
		return nil, fmt.Errorf("token cache has unexpected DeletedAt")
	}
	token.Key = key
	return &token, nil
}
