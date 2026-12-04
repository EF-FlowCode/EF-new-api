package service

import (
	"context"
	"testing"
	"time"

	"eflow.local/new-api/common"
	perfmetrics "eflow.local/new-api/pkg/perf_metrics"
	"github.com/stretchr/testify/require"
)

func TestModelCacheHitRatesFromMonitoringPipeline(t *testing.T) {
	server := useMonitoringRefreshRedis(t)
	monitoredGroupsMu.Lock()
	previous := monitoredGroupsCache
	monitoredGroupsCache = map[string]struct{}{"vip": {}, "cheap": {}}
	monitoredGroupsMu.Unlock()
	t.Cleanup(func() {
		monitoredGroupsMu.Lock()
		monitoredGroupsCache = previous
		monitoredGroupsMu.Unlock()
	})

	// Two channels of the same model add up; groups stay separate.
	RecordMonitoringMetric("vip", 1, true, 1000, 250, 1000, 0, "a", 0, "")
	RecordMonitoringMetric("vip", 2, true, 1000, 750, 1000, 0, "a", 0, "")
	RecordMonitoringMetric("cheap", 1, true, 400, 0, 1000, 0, "a", 0, "")
	// Model names may contain ':' — only the first one separates the kind.
	RecordMonitoringMetric("vip", 1, true, 200, 50, 1000, 0, "org:m", 0, "")
	// Failures and zero-prompt requests carry no cache sample.
	RecordMonitoringMetric("vip", 1, false, 0, 0, 1000, 0, "b", 500, "boom")
	RecordMonitoringMetric("vip", 1, true, 0, 0, 1000, 0, "b", 0, "")
	// Unmonitored groups are not recorded at all.
	RecordMonitoringMetric("hidden", 1, true, 100, 100, 1000, 0, "a", 0, "")

	now := time.Now().Unix()
	start := now - 24*3600
	// A bucket that ended before the window must be ignored.
	stale := modelCacheKey(start-start%modelCacheBucketSeconds-modelCacheBucketSeconds, "vip")
	server.HSet(stale, "ct:a", "999999", "pt:a", "1000000")

	result := perfmetrics.MonitoringModelsResult{
		Groups: map[string][]perfmetrics.MonitoringModel{
			"vip":   {{ModelName: "a", CacheHitRate: -1}, {ModelName: "b", CacheHitRate: -1}, {ModelName: "org:m", CacheHitRate: -1}},
			"cheap": {{ModelName: "a", CacheHitRate: -1}},
		},
		StartTime: start, EndTime: now, BucketSeconds: 3600,
	}
	FillModelCacheHitRates(context.Background(), &result)

	require.Equal(t, 50.0, result.Groups["vip"][0].CacheHitRate)
	require.Equal(t, -1.0, result.Groups["vip"][1].CacheHitRate, "no prompt sample means no data")
	require.Equal(t, 25.0, result.Groups["vip"][2].CacheHitRate)
	require.Equal(t, 0.0, result.Groups["cheap"][0].CacheHitRate)
	require.False(t, server.Exists(modelCacheKey(now-now%modelCacheBucketSeconds, "hidden")))

	ttl := server.TTL(modelCacheKey(now-now%modelCacheBucketSeconds, "vip"))
	require.Greater(t, ttl, 24*time.Hour, "buckets must outlive the 24h window")
}

func TestModelCacheHitRatesWithoutRedisKeepNoData(t *testing.T) {
	result := perfmetrics.MonitoringModelsResult{
		Groups:    map[string][]perfmetrics.MonitoringModel{"vip": {{ModelName: "a", CacheHitRate: -1}}},
		StartTime: 0, EndTime: 3600, BucketSeconds: 3600,
	}
	previous := common.RedisEnabled
	common.RedisEnabled = false
	t.Cleanup(func() { common.RedisEnabled = previous })
	FillModelCacheHitRates(context.Background(), &result)
	require.Equal(t, -1.0, result.Groups["vip"][0].CacheHitRate)
}
