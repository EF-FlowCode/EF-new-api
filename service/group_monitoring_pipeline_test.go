package service

import (
	"context"
	"fmt"
	"strconv"
	"sync"
	"testing"
	"time"

	"eflow.local/new-api/common"
	"eflow.local/new-api/internal/testdb"
	"eflow.local/new-api/model"
	"eflow.local/new-api/setting/operation_setting"
	"github.com/go-redis/redis/v8"
	"github.com/stretchr/testify/require"
)

// monitoringRedisRecorder 记录发往 Redis 的命令是逐条发的还是走 Pipeline（一次往返）发的。
type monitoringRedisRecorder struct {
	mu        sync.Mutex
	singles   []string
	pipelines [][]string
}

func (r *monitoringRedisRecorder) BeforeProcess(ctx context.Context, cmd redis.Cmder) (context.Context, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.singles = append(r.singles, cmd.Name())
	return ctx, nil
}

func (r *monitoringRedisRecorder) AfterProcess(context.Context, redis.Cmder) error { return nil }

func (r *monitoringRedisRecorder) BeforeProcessPipeline(ctx context.Context, cmds []redis.Cmder) (context.Context, error) {
	names := make([]string, 0, len(cmds))
	for _, cmd := range cmds {
		names = append(names, cmd.Name())
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.pipelines = append(r.pipelines, names)
	return ctx, nil
}

func (r *monitoringRedisRecorder) AfterProcessPipeline(context.Context, []redis.Cmder) error {
	return nil
}

func (r *monitoringRedisRecorder) pipelineSizes() []int {
	r.mu.Lock()
	defer r.mu.Unlock()
	sizes := make([]int, 0, len(r.pipelines))
	for _, names := range r.pipelines {
		sizes = append(sizes, len(names))
	}
	return sizes
}

func (r *monitoringRedisRecorder) singleCommands() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.singles...)
}

func TestHGetAllMonitoringBucketsBatchesByPipeline(t *testing.T) {
	server := useMonitoringRefreshRedis(t)
	recorder := &monitoringRedisRecorder{}
	common.RDB.AddHook(recorder)

	const missing = 123
	total := monitoringPipelineBatchSize*2 + 51
	keys := make([]string, 0, total)
	for i := range total {
		key := fmt.Sprintf("gm:b:1745740800:vip:%d", i)
		keys = append(keys, key)
		if i != missing {
			server.HSet(key, "s", strconv.Itoa(i))
		}
	}

	results := hgetAllMonitoringBuckets(context.Background(), keys)

	require.Len(t, results, total)
	for i, vals := range results {
		if i == missing {
			require.Nil(t, vals, "a bucket that does not exist stays nil")
			continue
		}
		require.Equal(t, map[string]string{"s": strconv.Itoa(i)}, vals, "result %d must belong to key %d", i, i)
	}
	require.Equal(t, []int{monitoringPipelineBatchSize, monitoringPipelineBatchSize, 51}, recorder.pipelineSizes())
	require.Empty(t, recorder.singleCommands(), "buckets must not be read one round trip per key")

	require.Empty(t, hgetAllMonitoringBuckets(context.Background(), nil))
	require.Len(t, recorder.pipelineSizes(), 3, "no keys means no round trip")

	// Redis 读失败：与逐 key HGETALL 失败时一样，每个位置都按「没有数据」返回。
	server.SetError("ERR unavailable")
	failed := hgetAllMonitoringBuckets(context.Background(), keys)
	require.Len(t, failed, total)
	for _, vals := range failed {
		require.Nil(t, vals)
	}
}

// 端到端：SCAN 到的桶和每渠道的最新桶都走 Pipeline 读取，聚合结果与逐 key 读取时的口径一致。
func TestRunRedisAggregationReadsBucketsThroughPipelines(t *testing.T) {
	db := testdb.OpenMySQL8(t, &model.Log{}, &model.ChannelMonitoringStat{}, &model.GroupMonitoringStat{}, &model.MonitoringHistory{})
	oldDB, oldLogDB := model.DB, model.LOG_DB
	model.DB, model.LOG_DB = db, db
	t.Cleanup(func() { model.DB, model.LOG_DB = oldDB, oldLogDB })
	server := useMonitoringRefreshRedis(t)
	recorder := &monitoringRedisRecorder{}
	common.RDB.AddHook(recorder)

	now := time.Now().Unix()
	latest := now / 60 * 60
	recent := latest - 10*60 // 可用率窗口(60 分钟)和缓存窗口(30 分钟)之内
	mid := latest - 45*60    // 只在可用率窗口之内
	old := latest - 3*3600   // 两个窗口之外
	bucketKey := func(ts int64, group string, channelId int) string {
		return fmt.Sprintf("gm:b:%d:%s:%d", ts, group, channelId)
	}

	// 450 个只有一个桶的渠道，保证桶读取和最新桶读取都跨多个 Pipeline 批次。
	const fillers = 450
	for channelId := 1; channelId <= fillers; channelId++ {
		server.HSet(bucketKey(recent, "vip", channelId), "t", "2", "s", "2", "pt", "100", "ct", "50", "rt", "400", "n", "2")
	}
	// 渠道 1001：两个桶累加；最新桶只有错误 → 离线；logs 里有 1 条计入可用率的错误。
	server.HSet(bucketKey(recent, "vip", 1001), "t", "4", "s", "3", "e", "1", "pt", "1000", "ct", "200", "rt", "4000", "n", "4", "fs", "900", "fc", "3")
	server.HSet(bucketKey(latest, "vip", 1001), "t", "1", "e", "1", "rt", "1000", "n", "1")
	require.NoError(t, db.Create(&model.Log{Type: model.LogTypeError, Group: "vip", ChannelId: 1001, CreatedAt: now - 60}).Error)
	// 渠道 1002：窗口内的桶在缓存窗口之外 → 缓存命中率无数据；更早的桶不参与统计。
	server.HSet(bucketKey(mid, "vip", 1002), "t", "5", "s", "5", "pt", "1000", "ct", "1000", "rt", "500", "n", "5")
	server.HSet(bucketKey(old, "vip", 1002), "t", "9", "e", "9", "rt", "900", "n", "9")
	// 只有窗口外的桶、未监控分组、格式不对的 key：都不产生统计行。
	server.HSet(bucketKey(old, "vip", 1003), "t", "1", "s", "1")
	server.HSet(bucketKey(recent, "other", 7), "t", "1", "s", "1")
	server.HSet("gm:b:abc:vip:1", "t", "1", "s", "1")

	runRedisAggregation(operation_setting.GroupMonitoringSetting{
		MonitoringGroups:          []string{"vip"},
		AvailabilityPeriodMinutes: 60,
		CacheHitPeriodMinutes:     30,
	})

	var stats []model.ChannelMonitoringStat
	require.NoError(t, db.Order("channel_id").Find(&stats).Error)
	require.Len(t, stats, fillers+2)
	byChannel := make(map[int]model.ChannelMonitoringStat, len(stats))
	for _, stat := range stats {
		require.Equal(t, "vip", stat.GroupName)
		byChannel[stat.ChannelId] = stat
	}

	for _, channelId := range []int{1, monitoringPipelineBatchSize, monitoringPipelineBatchSize + 1, fillers} {
		filler := byChannel[channelId]
		require.Equal(t, 100.0, filler.AvailabilityRate, "channel %d", channelId)
		require.Equal(t, 50.0, filler.CacheHitRate, "channel %d", channelId)
		require.Equal(t, 200, filler.AvgResponseTime, "channel %d", channelId)
		require.True(t, filler.IsOnline, "channel %d", channelId)
	}

	failing := byChannel[1001]
	require.Equal(t, 75.0, failing.AvailabilityRate, "3 redis successes / (3 + 1 error from logs)")
	require.Equal(t, 20.0, failing.CacheHitRate)
	require.Equal(t, 1000, failing.AvgResponseTime, "(4000 + 1000) / (4 + 1)")
	require.Equal(t, 300, failing.AvgFRT)
	require.False(t, failing.IsOnline, "latest bucket has only errors")

	cacheStale := byChannel[1002]
	require.Equal(t, 100.0, cacheStale.AvailabilityRate)
	require.Equal(t, -1.0, cacheStale.CacheHitRate, "bucket is outside the cache window")
	require.Equal(t, 100, cacheStale.AvgResponseTime)
	require.True(t, cacheStale.IsOnline, "latest bucket is the in-window one")

	var group model.GroupMonitoringStat
	require.NoError(t, db.Where("group_name = ?", "vip").First(&group).Error)
	require.Equal(t, fillers+2, group.TotalChannels)
	require.Equal(t, fillers+1, group.OnlineChannels)
	// 成功 450*2 + 3 + 5，错误 1（来自 logs）。
	require.InDelta(t, 908.0/909.0*100, group.AvailabilityRate, 0.001)

	for _, name := range recorder.singleCommands() {
		require.NotEqual(t, "hgetall", name, "buckets must not be read one round trip per key")
	}
	pipelined := 0
	for _, size := range recorder.pipelineSizes() {
		require.LessOrEqual(t, size, monitoringPipelineBatchSize)
		pipelined += size
	}
	// 扫到的受监控桶 450 + 2 + 2 + 1，加上 452 个渠道各读一次最新桶。
	require.Equal(t, fillers+5+fillers+2, pipelined)
}
