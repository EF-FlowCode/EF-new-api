package service

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"eflow.local/new-api/common"
	"eflow.local/new-api/model"
	"eflow.local/new-api/setting/operation_setting"
	"eflow.local/new-api/setting/ratio_setting"
	"github.com/go-redis/redis/v8"
)

const monitoringRefreshKey = "gm:refresh:pending"

var ErrMonitoringRefreshUnavailable = errors.New("monitoring refresh unavailable; please retry later")

var acknowledgeMonitoringRefresh = redis.NewScript(`
if redis.call('GET', KEYS[1]) == ARGV[1] then
    return redis.call('DEL', KEYS[1])
end
return 0
`)

var (
	aggregationRunning int32
	triggerCh          = make(chan struct{}, 1)
)

func StartGroupMonitoringAggregation() {
	common.GroupMonitoringHook = func(group string, channelId int, isSuccess bool, promptTokens, cacheTokens, useTimeMs, frtMs int, modelName string, statusCode int, content string, interruptedAfterOutput bool) {
		recordMonitoringMetric(group, channelId, isSuccess, promptTokens, cacheTokens, useTimeMs, frtMs, modelName, statusCode, content, interruptedAfterOutput)
	}
	refreshMonitoredGroupsCache()
	if !common.IsMasterNode {
		go func() {
			ticker := time.NewTicker(time.Duration(common.SyncFrequency) * time.Second)
			defer ticker.Stop()
			for range ticker.C {
				refreshMonitoredGroupsCache()
			}
		}()
		return
	}
	go monitoringLoop()
}

func monitoringLoop() {
	runAggregationCycle()

	cfg := operation_setting.GetGroupMonitoringSetting()
	interval := cfg.AggregationIntervalMinutes
	if interval <= 0 {
		interval = 5
	}
	ticker := time.NewTicker(time.Duration(interval) * time.Minute)
	defer ticker.Stop()
	refreshTicker := time.NewTicker(time.Second)
	defer refreshTicker.Stop()

	for {
		select {
		case <-ticker.C:
			refreshMonitoredGroupsCache()
			runAggregationCycle()
		case <-triggerCh:
			refreshMonitoredGroupsCache()
			runAggregationCycle()
		case <-refreshTicker.C:
			if err := processPendingMonitoringRefresh(model.ReloadOptions, runAggregationCycle); err != nil {
				common.SysError("group monitoring refresh failed: " + err.Error())
			}
		}
	}
}

func TriggerAggregationRefresh() (bool, error) {
	if common.RedisEnabled {
		if common.RDB == nil {
			return false, ErrMonitoringRefreshUnavailable
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		// One durable, coalesced signal. A new generation survives an in-flight refresh.
		if err := common.RDB.Set(ctx, monitoringRefreshKey, common.GenerateVerificationCode(0), 0).Err(); err != nil {
			return false, ErrMonitoringRefreshUnavailable
		}
		return true, nil
	}
	if !common.IsMasterNode {
		return false, ErrMonitoringRefreshUnavailable
	}
	if !atomic.CompareAndSwapInt32(&aggregationRunning, 0, 1) {
		return false, nil
	}
	atomic.StoreInt32(&aggregationRunning, 0)
	select {
	case triggerCh <- struct{}{}:
	default:
	}
	return true, nil
}

func processPendingMonitoringRefresh(reload func() error, aggregate func()) error {
	if !common.IsMasterNode || !common.RedisEnabled {
		return nil
	}
	if common.RDB == nil {
		return ErrMonitoringRefreshUnavailable
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	generation, err := common.RDB.Get(ctx, monitoringRefreshKey).Result()
	cancel()
	if errors.Is(err, redis.Nil) {
		return nil
	}
	if err != nil {
		return ErrMonitoringRefreshUnavailable
	}
	if err := reload(); err != nil {
		return err
	}
	refreshMonitoredGroupsCache()
	aggregate()
	ctx, cancel = context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return acknowledgeMonitoringRefresh.Run(ctx, common.RDB, []string{monitoringRefreshKey}, generation).Err()
}

type bucketData struct {
	Total        int64
	Success      int64
	Error        int64
	CacheTokens  int64
	PromptTokens int64
	RespTimeMs   int64
	RespCount    int64 // 响应时间样本数（全部请求）
	FRTSumMs     int64
	FRTCount     int64
	// InterruptedAfterOutput（eflow）：成功里「已送达后中断、按已交付部分结算」的流条数，
	// 只计数，不影响可用率。
	InterruptedAfterOutput int64
}

type channelKey struct {
	Group     string
	ChannelId int
}

func runAggregationCycle() {
	if !atomic.CompareAndSwapInt32(&aggregationRunning, 0, 1) {
		return
	}
	defer atomic.StoreInt32(&aggregationRunning, 0)

	cfg := operation_setting.GetGroupMonitoringSetting()
	// eflow: 规则（prefix* / !排除）在这里一次性展开成具体分组，下游聚合函数照旧按分组名处理。
	cfg.MonitoringGroups = MonitoredGroups(cfg)
	if len(cfg.MonitoringGroups) == 0 {
		return
	}

	if common.RedisEnabled {
		runRedisAggregation(cfg)
	} else {
		runDBFallbackAggregation(cfg)
	}
}

// computeFilteredErrorCounts 读时按当前排除规则，从 logs 现算每个 (group, channel) 在窗口内
// 的「计入可用率」错误条数。eflow: 这是把可用率排除从写时挪到读时的关键——错误数不再依赖
// Redis 里写死的 e 计数，改配置后下个聚合周期即按新规则全量重判，可回溯。命中排除的错误整条
// 丢弃（既不进 error 也不进 total），与写时语义一致。
// 查询失败时返回错误：调用方必须放弃本轮，否则错误数为 0 会把可用率写成 100%。
func computeFilteredErrorCounts(cfg operation_setting.GroupMonitoringSetting, sinceTs int64, monitoredSet map[string]struct{}) (map[channelKey]int64, error) {
	rows, err := model.GetMonitoringErrorRows(sinceTs)
	if err != nil {
		return nil, fmt.Errorf("fetch error logs: %w", err)
	}
	// 只反查错误行自己的 request_id 有没有成功过，不拉窗口内全部成功请求。
	requestIds := make([]string, 0, len(rows))
	for _, r := range rows {
		requestIds = append(requestIds, r.RequestId)
	}
	succeeded, err := model.GetMonitoringSuccessfulRequestIds(sinceTs, requestIds)
	if err != nil {
		return nil, fmt.Errorf("fetch successful request ids: %w", err)
	}
	return countFilteredFinalErrors(cfg, rows, succeeded, monitoredSet), nil
}

func countFilteredFinalErrors(cfg operation_setting.GroupMonitoringSetting, rows []model.MonitoringErrorRow, succeeded map[string]struct{}, monitoredSet map[string]struct{}) map[channelKey]int64 {
	finalRows := make(map[string]model.MonitoringErrorRow)
	legacyRows := make([]model.MonitoringErrorRow, 0)
	for _, r := range rows {
		if r.RequestId == "" {
			legacyRows = append(legacyRows, r)
			continue
		}
		if _, ok := succeeded[r.RequestId]; !ok {
			finalRows[r.RequestId] = r
		}
	}
	for _, r := range finalRows {
		legacyRows = append(legacyRows, r)
	}

	result := make(map[channelKey]int64)
	for _, r := range legacyRows {
		if _, ok := monitoredSet[r.Group]; !ok {
			continue
		}
		statusCode := 0
		if r.Other != "" {
			var other map[string]any
			if err := common.UnmarshalJsonStr(r.Other, &other); err == nil {
				if v, ok := other["status_code"]; ok {
					switch n := v.(type) {
					case float64:
						statusCode = int(n)
					case int:
						statusCode = n
					}
				}
			}
		}
		if cfg.IsAvailabilityExcluded(statusCode, r.ModelName, r.Content) {
			continue
		}
		result[channelKey{Group: r.Group, ChannelId: r.ChannelId}]++
	}
	return result
}

// monitoringPipelineBatchSize 是批量读桶时每个 Pipeline（一次往返）里的 HGETALL 个数。
const monitoringPipelineBatchSize = 200

// hgetAllMonitoringBuckets 用 Pipeline 分批读取多个桶，返回值与 keys 等长、按下标一一对应。
// 读取失败或桶不存在的位置是 nil，调用方按「没有数据」处理，与原先逐 key HGETALL 时一致。
func hgetAllMonitoringBuckets(ctx context.Context, keys []string) []map[string]string {
	results := make([]map[string]string, len(keys))
	for start := 0; start < len(keys); start += monitoringPipelineBatchSize {
		end := min(start+monitoringPipelineBatchSize, len(keys))
		pipe := common.RDB.Pipeline()
		cmds := make([]*redis.StringStringMapCmd, 0, end-start)
		for _, key := range keys[start:end] {
			cmds = append(cmds, pipe.HGetAll(ctx, key))
		}
		// 整批失败时每条命令都带着错误，下面逐条判断即可。
		_, _ = pipe.Exec(ctx)
		for i, cmd := range cmds {
			vals, err := cmd.Result()
			if err != nil || len(vals) == 0 {
				continue
			}
			results[start+i] = vals
		}
	}
	return results
}

func runRedisAggregation(cfg operation_setting.GroupMonitoringSetting) {
	now := time.Now().Unix()
	availStart := now - int64(cfg.AvailabilityPeriodMinutes*60)
	cacheStart := now - int64(cfg.CacheHitPeriodMinutes*60)

	monitoredSet := make(map[string]struct{}, len(cfg.MonitoringGroups))
	for _, g := range cfg.MonitoringGroups {
		monitoredSet[g] = struct{}{}
	}

	ctx := context.Background()
	var cursor uint64
	channelAvailData := make(map[channelKey]*bucketData)
	channelCacheData := make(map[channelKey]*bucketData)
	channelLatestBucket := make(map[channelKey]int64)

	for {
		keys, nextCursor, err := common.RDB.Scan(ctx, cursor, "gm:b:*", 200).Result()
		if err != nil {
			// 扫描不完整时放弃本轮，保留上一轮快照，避免写入残缺统计。
			common.SysError("group monitoring: redis scan error: " + err.Error())
			return
		}

		// 先筛出本页要读的桶，再用 Pipeline 批量 HGETALL，不逐 key 往返。
		type scannedBucket struct {
			ts int64
			ck channelKey
		}
		buckets := make([]scannedBucket, 0, len(keys))
		bucketKeys := make([]string, 0, len(keys))
		for _, key := range keys {
			bucketTs, group, chId, ok := parseMonitoringKey(key)
			if !ok {
				continue
			}
			if _, monitored := monitoredSet[group]; !monitored {
				continue
			}
			buckets = append(buckets, scannedBucket{ts: bucketTs, ck: channelKey{Group: group, ChannelId: chId}})
			bucketKeys = append(bucketKeys, key)
		}

		for i, vals := range hgetAllMonitoringBuckets(ctx, bucketKeys) {
			if len(vals) == 0 {
				continue
			}

			bd := parseBucketValues(vals)
			bucketTs, ck := buckets[i].ts, buckets[i].ck

			if bucketTs >= availStart {
				agg, ok := channelAvailData[ck]
				if !ok {
					agg = &bucketData{}
					channelAvailData[ck] = agg
				}
				agg.Total += bd.Total
				agg.Success += bd.Success
				agg.Error += bd.Error
				agg.RespTimeMs += bd.RespTimeMs
				agg.RespCount += bd.RespCount
				agg.FRTSumMs += bd.FRTSumMs
				agg.FRTCount += bd.FRTCount
				agg.InterruptedAfterOutput += bd.InterruptedAfterOutput
			}

			if bucketTs >= cacheStart {
				agg, ok := channelCacheData[ck]
				if !ok {
					agg = &bucketData{}
					channelCacheData[ck] = agg
				}
				agg.CacheTokens += bd.CacheTokens
				agg.PromptTokens += bd.PromptTokens
			}

			if bucketTs > channelLatestBucket[ck] {
				channelLatestBucket[ck] = bucketTs
			}
		}

		cursor = nextCursor
		if cursor == 0 {
			break
		}
	}

	// eflow: 错误数读时从 logs 现算（可回溯排除）；成功数仍取上面 Redis 扫描的结果。
	filteredErr, err := computeFilteredErrorCounts(cfg, availStart, monitoredSet)
	if err != nil {
		common.SysError("group monitoring: skip cycle, " + err.Error())
		return
	}
	// 只有错误、没有 Redis 成功桶的渠道，补一个空条目，确保它进入下面的统计循环。
	for ck := range filteredErr {
		if _, ok := channelAvailData[ck]; !ok {
			channelAvailData[ck] = &bucketData{}
		}
	}

	groupRatios := ratio_setting.GetGroupRatioCopy()

	type groupAgg struct {
		totalRequests  int64
		totalSuccess   int64
		totalCacheTok  int64
		totalPromptTok int64
		totalRespMs    int64
		respCount      int64
		totalFRTMs     int64
		totalFRTCount  int64
		interrupted    int64
		onlineChannels int
		totalChannels  int
		lastTestModel  string
	}
	groupStats := make(map[string]*groupAgg)

	channelStats := make([]*model.ChannelMonitoringStat, 0)

	// 每个渠道的最新桶（判在线用）也改成 Pipeline 一次批量读回，不在下面的循环里逐渠道往返。
	latestChannels := make([]channelKey, 0, len(channelAvailData))
	latestKeys := make([]string, 0, len(channelAvailData))
	for ck := range channelAvailData {
		latestChannels = append(latestChannels, ck)
		latestKeys = append(latestKeys, fmt.Sprintf("gm:b:%d:%s:%d", channelLatestBucket[ck], ck.Group, ck.ChannelId))
	}
	latestBuckets := make(map[channelKey]map[string]string, len(latestChannels))
	for i, vals := range hgetAllMonitoringBuckets(ctx, latestKeys) {
		latestBuckets[latestChannels[i]] = vals
	}

	for ck, avail := range channelAvailData {
		stat := &model.ChannelMonitoringStat{
			GroupName:              ck.Group,
			ChannelId:              ck.ChannelId,
			InterruptedAfterOutput: avail.InterruptedAfterOutput,
		}

		// eflow: 可用率 = Redis 成功 / (Redis 成功 + logs 过滤后错误)。被排除的错误不进分母。
		errCount := filteredErr[ck]
		availTotal := avail.Success + errCount
		if availTotal > 0 {
			stat.AvailabilityRate = float64(avail.Success) / float64(availTotal) * 100
		} else {
			stat.AvailabilityRate = -1
		}

		if cache, ok := channelCacheData[ck]; ok && cache.PromptTokens > 0 {
			stat.CacheHitRate = float64(cache.CacheTokens) / float64(cache.PromptTokens) * 100
		} else {
			stat.CacheHitRate = -1
		}

		// 响应时间分母用全量请求数 n（rt 对所有请求记录，与可用率口径相互独立）。
		if avail.RespCount > 0 {
			stat.AvgResponseTime = int(avail.RespTimeMs / avail.RespCount)
		}
		if avail.FRTCount > 0 {
			stat.AvgFRT = int(avail.FRTSumMs / avail.FRTCount)
		}

		latestBD := parseBucketValues(latestBuckets[ck])
		stat.IsOnline = latestBD.Total > 0 && (latestBD.Error == 0 || latestBD.Success > 0)

		channelStats = append(channelStats, stat)

		ga, ok := groupStats[ck.Group]
		if !ok {
			ga = &groupAgg{}
			groupStats[ck.Group] = ga
		}
		ga.totalRequests += availTotal
		ga.totalSuccess += avail.Success
		if cache, ok := channelCacheData[ck]; ok {
			ga.totalCacheTok += cache.CacheTokens
			ga.totalPromptTok += cache.PromptTokens
		}
		ga.totalRespMs += avail.RespTimeMs
		ga.respCount += avail.RespCount
		ga.totalFRTMs += avail.FRTSumMs
		ga.totalFRTCount += avail.FRTCount
		ga.interrupted += avail.InterruptedAfterOutput
		ga.totalChannels++
		if stat.IsOnline {
			ga.onlineChannels++
		}
	}

	upsertChannelStatsAndResetStale(cfg.MonitoringGroups, channelStats, now)

	for _, groupName := range cfg.MonitoringGroups {
		ga, ok := groupStats[groupName]
		if !ok {
			ga = &groupAgg{}
		}

		stat := &model.GroupMonitoringStat{
			GroupName:              groupName,
			OnlineChannels:         ga.onlineChannels,
			TotalChannels:          ga.totalChannels,
			GroupRatio:             groupRatios[groupName],
			InterruptedAfterOutput: ga.interrupted,
		}

		if ga.totalRequests > 0 {
			stat.AvailabilityRate = float64(ga.totalSuccess) / float64(ga.totalRequests) * 100
		} else {
			stat.AvailabilityRate = -1
		}

		if ga.totalPromptTok > 0 {
			stat.CacheHitRate = float64(ga.totalCacheTok) / float64(ga.totalPromptTok) * 100
		} else {
			stat.CacheHitRate = -1
		}

		if ga.respCount > 0 {
			stat.AvgResponseTime = int(ga.totalRespMs / ga.respCount)
		}
		if ga.totalFRTCount > 0 {
			stat.AvgFRT = int(ga.totalFRTMs / ga.totalFRTCount)
		}

		if err := model.UpsertGroupMonitoringStat(stat); err != nil {
			common.SysError("group monitoring: upsert group stat error: " + err.Error())
		}

		_ = model.InsertMonitoringHistory(&model.MonitoringHistory{
			GroupName:        groupName,
			AvailabilityRate: stat.AvailabilityRate,
			CacheHitRate:     stat.CacheHitRate,
			RecordedAt:       time.Now().Unix(),
		})
	}

	cleanupThreshold := time.Now().Add(-30 * 24 * time.Hour).Unix()
	_ = model.CleanupOldMonitoringHistory(cleanupThreshold)
}

// upsertChannelStatsAndResetStale 写入本轮有数据的渠道统计；写入成功后才把窗口内无数据的
// 渠道置为"无数据"，避免写入失败时把所有渠道误判为过期。
func upsertChannelStatsAndResetStale(groups []string, channelStats []*model.ChannelMonitoringStat, cycleStart int64) {
	if len(channelStats) > 0 {
		if err := model.BatchUpsertChannelMonitoringStats(channelStats); err != nil {
			common.SysError("group monitoring: upsert channel stats error: " + err.Error())
			return
		}
	}
	if err := model.ResetStaleChannelMonitoringStats(groups, cycleStart); err != nil {
		common.SysError("group monitoring: reset stale channel stats error: " + err.Error())
	}
}

func runDBFallbackAggregation(cfg operation_setting.GroupMonitoringSetting) {
	now := time.Now().Unix()
	availStart := now - int64(cfg.AvailabilityPeriodMinutes*60)

	monitoredSet := make(map[string]struct{}, len(cfg.MonitoringGroups))
	for _, g := range cfg.MonitoringGroups {
		monitoredSet[g] = struct{}{}
	}

	groupRatios := ratio_setting.GetGroupRatioCopy()

	type dbAgg struct {
		Total   int64
		Success int64
		RespMs  int64
	}

	rows, err := model.AggregateLogsForMonitoring(availStart)
	if err != nil {
		common.SysError("group monitoring: db fallback query error: " + err.Error())
		return
	}

	channelAgg := make(map[channelKey]*dbAgg)
	for _, row := range rows {
		if _, ok := monitoredSet[row.Group]; !ok {
			continue
		}
		ck := channelKey{Group: row.Group, ChannelId: row.ChannelId}
		agg, ok := channelAgg[ck]
		if !ok {
			agg = &dbAgg{}
			channelAgg[ck] = agg
		}
		agg.Total += row.Count
		if row.LogType == 2 {
			agg.Success += row.Count
		}
		agg.RespMs += row.SumTime * 1000
	}

	type groupFallbackAgg struct {
		totalReq     int64
		totalSuccess int64
		totalRespMs  int64
		online       int
		total        int
	}
	groupAggs := make(map[string]*groupFallbackAgg)

	var channelStats []*model.ChannelMonitoringStat
	for ck, agg := range channelAgg {
		stat := &model.ChannelMonitoringStat{
			GroupName:    ck.Group,
			ChannelId:    ck.ChannelId,
			CacheHitRate: -1,
		}
		if agg.Total > 0 {
			stat.AvailabilityRate = float64(agg.Success) / float64(agg.Total) * 100
			stat.AvgResponseTime = int(agg.RespMs / agg.Total)
			stat.IsOnline = agg.Success > 0
		} else {
			stat.AvailabilityRate = -1
		}
		channelStats = append(channelStats, stat)

		ga, ok := groupAggs[ck.Group]
		if !ok {
			ga = &groupFallbackAgg{}
			groupAggs[ck.Group] = ga
		}
		ga.totalReq += agg.Total
		ga.totalSuccess += agg.Success
		ga.totalRespMs += agg.RespMs
		ga.total++
		if stat.IsOnline {
			ga.online++
		}
	}

	upsertChannelStatsAndResetStale(cfg.MonitoringGroups, channelStats, now)

	for _, groupName := range cfg.MonitoringGroups {
		ga := groupAggs[groupName]
		stat := &model.GroupMonitoringStat{
			GroupName:  groupName,
			GroupRatio: groupRatios[groupName],
		}
		if ga != nil {
			stat.TotalChannels = ga.total
			stat.OnlineChannels = ga.online
			if ga.totalReq > 0 {
				stat.AvailabilityRate = float64(ga.totalSuccess) / float64(ga.totalReq) * 100
				stat.AvgResponseTime = int(ga.totalRespMs / ga.totalReq)
			} else {
				stat.AvailabilityRate = -1
			}
		} else {
			stat.AvailabilityRate = -1
		}
		stat.CacheHitRate = -1

		_ = model.UpsertGroupMonitoringStat(stat)
		_ = model.InsertMonitoringHistory(&model.MonitoringHistory{
			GroupName:        groupName,
			AvailabilityRate: stat.AvailabilityRate,
			CacheHitRate:     stat.CacheHitRate,
			RecordedAt:       time.Now().Unix(),
		})
	}

	cleanupThreshold := time.Now().Add(-30 * 24 * time.Hour).Unix()
	_ = model.CleanupOldMonitoringHistory(cleanupThreshold)
}

func parseMonitoringKey(key string) (bucketTs int64, group string, channelId int, ok bool) {
	// key format: gm:b:{bucket_ts}:{group}:{channel_id}
	parts := strings.SplitN(key, ":", 5)
	if len(parts) != 5 || parts[0] != "gm" || parts[1] != "b" {
		return 0, "", 0, false
	}
	var err error
	bucketTs, err = strconv.ParseInt(parts[2], 10, 64)
	if err != nil {
		return 0, "", 0, false
	}
	group = parts[3]
	channelId, err = strconv.Atoi(parts[4])
	if err != nil {
		return 0, "", 0, false
	}
	return bucketTs, group, channelId, true
}

func parseBucketValues(vals map[string]string) bucketData {
	var bd bucketData
	if v, ok := vals["t"]; ok {
		bd.Total, _ = strconv.ParseInt(v, 10, 64)
	}
	if v, ok := vals["s"]; ok {
		bd.Success, _ = strconv.ParseInt(v, 10, 64)
	}
	if v, ok := vals["e"]; ok {
		bd.Error, _ = strconv.ParseInt(v, 10, 64)
	}
	if v, ok := vals["ct"]; ok {
		bd.CacheTokens, _ = strconv.ParseInt(v, 10, 64)
	}
	if v, ok := vals["pt"]; ok {
		bd.PromptTokens, _ = strconv.ParseInt(v, 10, 64)
	}
	if v, ok := vals["rt"]; ok {
		bd.RespTimeMs, _ = strconv.ParseInt(v, 10, 64)
	}
	if v, ok := vals["n"]; ok {
		bd.RespCount, _ = strconv.ParseInt(v, 10, 64)
	} else {
		// 旧版本写入的桶没有 n，只能退回 t（与旧口径一致）。
		bd.RespCount = bd.Total
	}
	if v, ok := vals["fs"]; ok {
		bd.FRTSumMs, _ = strconv.ParseInt(v, 10, 64)
	}
	if v, ok := vals["fc"]; ok {
		bd.FRTCount, _ = strconv.ParseInt(v, 10, 64)
	}
	if v, ok := vals["ia"]; ok {
		bd.InterruptedAfterOutput, _ = strconv.ParseInt(v, 10, 64)
	}
	return bd
}

// Exported for testing
var ParseMonitoringKey = parseMonitoringKey
var ParseBucketValues = parseBucketValues
