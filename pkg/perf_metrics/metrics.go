package perfmetrics

import (
	"math"
	"slices"
	"sort"
	"sync"
	"time"

	"eflow.local/new-api/model"
	relaycommon "eflow.local/new-api/relay/common"
	"eflow.local/new-api/setting/operation_setting"
	"eflow.local/new-api/setting/perf_metrics_setting"
)

var hotBuckets sync.Map

// seriesSchema is a stable client cache/schema marker. Do not change it when
// hiding fields or making response-only privacy hardening changes.
const seriesSchema = "dbcd0a3c01b55203"

func Init() {
	go flushLoop()
}

func RecordRelaySample(info *relaycommon.RelayInfo, success bool, outputTokens int64) {
	recordRelaySample(info, success, outputTokens, 0, "")
}

func RecordRelayErrorSample(info *relaycommon.RelayInfo, statusCode int, content string) {
	recordRelaySample(info, false, 0, statusCode, content)
}

// 提前取消没有消费样本，单独计入新指标，不能污染旧可用率。
func RecordRelayCancellation(info *relaycommon.RelayInfo) {
	if info == nil || !info.IsStream || !shouldRecordRelaySample(operation_setting.GetGroupMonitoringSetting(), info.OriginModelName, 0, "") {
		return
	}
	Record(Sample{Model: info.OriginModelName, Group: info.UsingGroup, Cancelled: true, CancelOnly: true})
}

func recordRelaySample(info *relaycommon.RelayInfo, success bool, outputTokens int64, statusCode int, content string) {
	if info == nil {
		return
	}
	availabilitySetting := operation_setting.GetGroupMonitoringSetting()
	if !shouldRecordRelaySample(availabilitySetting, info.OriginModelName, statusCode, content) {
		return
	}
	now := time.Now()
	hasTtft := info.IsStream && info.HasSendResponse()
	ttftMs := int64(0)
	if hasTtft {
		ttftMs = info.FirstResponseTime.Sub(info.StartTime).Milliseconds()
	}
	latencyMs := now.Sub(info.StartTime).Milliseconds()
	generationMs := latencyMs
	if hasTtft {
		generationMs = now.Sub(info.FirstResponseTime).Milliseconds()
	}
	if generationMs <= 0 {
		generationMs = latencyMs
	}
	status := info.StreamStatus
	delivered, observed := status.Delivery()
	if !observed {
		delivered = info.SendResponseCount > 0
	}
	interrupted := status != nil && delivered && (status.IsServerSideError() || status.HandlerStoppedWithError())
	Record(Sample{
		Interrupted:  interrupted,
		Cancelled:    status.ClientCancelled(),
		Failed:       status.ResponseFailed() || status.MissingTerminal(),
		Model:        info.OriginModelName,
		Group:        info.UsingGroup,
		LatencyMs:    latencyMs,
		TtftMs:       ttftMs,
		HasTtft:      hasTtft,
		Success:      success,
		OutputTokens: outputTokens,
		GenerationMs: generationMs,
	})
}

func shouldRecordRelaySample(setting operation_setting.GroupMonitoringSetting, modelName string, statusCode int, content string) bool {
	return !setting.IsAvailabilityExcluded(statusCode, modelName, content)
}

func Record(sample Sample) {
	setting := perf_metrics_setting.GetSetting()
	if !setting.Enabled || sample.Model == "" {
		return
	}
	if sample.Group == "" {
		sample.Group = "default"
	}
	if sample.LatencyMs < 0 {
		sample.LatencyMs = 0
	}

	key := bucketKey{
		model:    sample.Model,
		group:    sample.Group,
		bucketTs: bucketStart(time.Now().Unix()),
	}
	actual, _ := hotBuckets.LoadOrStore(key, &atomicBucket{})
	actual.(*atomicBucket).add(sample)
}

func Query(params QueryParams) (QueryResult, error) {
	if params.Hours <= 0 {
		params.Hours = 24
	}
	if params.Hours > 24*30 {
		params.Hours = 24 * 30
	}
	endTs := time.Now().Unix()
	startTs := endTs - int64(params.Hours)*3600

	merged := map[bucketKey]counters{}
	rows, err := model.GetPerfMetrics(params.Model, params.Group, startTs, endTs)
	if err != nil {
		return QueryResult{}, err
	}
	for _, row := range rows {
		mergeCounters(merged, bucketKey{
			model:    row.ModelName,
			group:    row.Group,
			bucketTs: row.BucketTs,
		}, counters{
			outcomeCount:     row.OutcomeCount,
			completeCount:    row.CompleteCount,
			interruptedCount: row.InterruptedCount,
			cancelledCount:   row.CancelledCount,
			requestCount:     row.RequestCount,
			successCount:     row.SuccessCount,
			totalLatencyMs:   row.TotalLatencyMs,
			ttftSumMs:        row.TtftSumMs,
			ttftCount:        row.TtftCount,
			outputTokens:     row.OutputTokens,
			generationMs:     row.GenerationMs,
		})
	}

	hotBuckets.Range(func(key, value any) bool {
		k := key.(bucketKey)
		if k.model != params.Model || k.bucketTs < startTs || k.bucketTs > endTs {
			return true
		}
		if params.Group != "" && k.group != params.Group {
			return true
		}
		mergeCounters(merged, k, value.(*atomicBucket).snapshot())
		return true
	})

	return buildQueryResult(params.Model, merged), nil
}

func QuerySummaryAll(hours int, groups []string) (SummaryAllResult, error) {
	if hours <= 0 {
		hours = 24
	}
	if hours > 24*30 {
		hours = 24 * 30
	}
	endTs := time.Now().Unix()
	startTs := endTs - int64(hours)*3600
	allowedGroups := allowedGroupSet(groups)

	rows, err := model.GetPerfMetricsSummaryAll(startTs, endTs, groups)
	if err != nil {
		return SummaryAllResult{}, err
	}

	totals := map[string]counters{}
	for _, row := range rows {
		totals[row.ModelName] = counters{
			outcomeCount:     row.OutcomeCount,
			completeCount:    row.CompleteCount,
			interruptedCount: row.InterruptedCount,
			cancelledCount:   row.CancelledCount,
			requestCount:     row.RequestCount,
			successCount:     row.SuccessCount,
			totalLatencyMs:   row.TotalLatencyMs,
			outputTokens:     row.OutputTokens,
			generationMs:     row.GenerationMs,
		}
	}

	// Per (model, bucket) latency for the leaderboard sparkline. Only latency
	// totals are aggregated here — no token volume — so the emitted series stays
	// desensitized.
	type latBucket struct {
		totalLatencyMs int64
		requestCount   int64
	}
	latSeries := map[string]map[int64]*latBucket{}
	addLat := func(modelName string, ts, lat, req int64) {
		if req == 0 {
			return
		}
		m := latSeries[modelName]
		if m == nil {
			m = map[int64]*latBucket{}
			latSeries[modelName] = m
		}
		b := m[ts]
		if b == nil {
			b = &latBucket{}
			m[ts] = b
		}
		b.totalLatencyMs += lat
		b.requestCount += req
	}
	if bucketRows, berr := model.GetPerfMetricsBucketedAll(startTs, endTs, groups); berr == nil {
		for _, r := range bucketRows {
			addLat(r.ModelName, r.BucketTs, r.TotalLatencyMs, r.RequestCount)
		}
	}

	hotBuckets.Range(func(key, value any) bool {
		k := key.(bucketKey)
		if k.bucketTs < startTs || k.bucketTs > endTs {
			return true
		}
		if allowedGroups != nil {
			if _, ok := allowedGroups[k.group]; !ok {
				return true
			}
		}
		snap := value.(*atomicBucket).snapshot()
		if snap.requestCount == 0 && snap.outcomeCount == 0 {
			return true
		}
		cur := totals[k.model]
		cur.merge(snap)
		totals[k.model] = cur
		addLat(k.model, k.bucketTs, snap.totalLatencyMs, snap.requestCount)
		return true
	})

	models := make([]ModelSummary, 0, len(totals))
	for name, total := range totals {
		if total.requestCount == 0 && total.outcomeCount == 0 {
			continue
		}
		avgLatency := avg(total.totalLatencyMs, total.requestCount)
		successRate := successRate(total)
		avgTps := 0.0
		if total.generationMs > 0 {
			avgTps = float64(total.outputTokens) / (float64(total.generationMs) / 1000.0)
		}
		var series []int64
		if buckets := latSeries[name]; len(buckets) > 0 {
			tss := make([]int64, 0, len(buckets))
			for ts := range buckets {
				tss = append(tss, ts)
			}
			slices.Sort(tss)
			series = make([]int64, 0, len(tss))
			for _, ts := range tss {
				b := buckets[ts]
				series = append(series, avg(b.totalLatencyMs, b.requestCount))
			}
		}
		models = append(models, ModelSummary{
			outcomeRates:  rates(total),
			ModelName:     name,
			AvgLatencyMs:  avgLatency,
			SuccessRate:   math.Round(successRate*100) / 100,
			AvgTps:        math.Round(avgTps*100) / 100,
			LatencySeries: series,
			RequestCount:  total.requestCount,
		})
	}
	sort.Slice(models, func(i, j int) bool {
		return models[i].RequestCount > models[j].RequestCount
	})

	return SummaryAllResult{Models: models}, nil
}

func allowedGroupSet(groups []string) map[string]struct{} {
	if groups == nil {
		return nil
	}
	allowed := make(map[string]struct{}, len(groups))
	for _, group := range groups {
		allowed[group] = struct{}{}
	}
	return allowed
}

func bucketStart(ts int64) int64 {
	bucketSeconds := perf_metrics_setting.GetBucketSeconds()
	if bucketSeconds <= 0 {
		bucketSeconds = 3600
	}
	return ts - (ts % bucketSeconds)
}

func mergeCounters(merged map[bucketKey]counters, key bucketKey, value counters) {
	if value.requestCount == 0 && value.outcomeCount == 0 {
		return
	}
	current := merged[key]
	current.merge(value)
	merged[key] = current
}

func buildQueryResult(modelName string, merged map[bucketKey]counters) QueryResult {
	groupBuckets := map[string]map[int64]counters{}
	for key, value := range merged {
		if value.requestCount == 0 && value.outcomeCount == 0 {
			continue
		}
		if _, ok := groupBuckets[key.group]; !ok {
			groupBuckets[key.group] = map[int64]counters{}
		}
		groupBuckets[key.group][key.bucketTs] = value
	}

	groups := make([]string, 0, len(groupBuckets))
	for group := range groupBuckets {
		groups = append(groups, group)
	}
	sort.Strings(groups)

	results := make([]GroupResult, 0, len(groups))
	for _, group := range groups {
		buckets := groupBuckets[group]
		timestamps := make([]int64, 0, len(buckets))
		for ts := range buckets {
			timestamps = append(timestamps, ts)
		}
		slices.Sort(timestamps)

		total := counters{}
		series := make([]BucketPoint, 0, len(timestamps))
		for _, ts := range timestamps {
			value := buckets[ts]
			total.merge(value)
			series = append(series, bucketPoint(ts, value))
		}

		results = append(results, GroupResult{
			outcomeRates: rates(total),
			Group:        group,
			AvgTtftMs:    avg(total.ttftSumMs, total.ttftCount),
			AvgLatencyMs: avg(total.totalLatencyMs, total.requestCount),
			SuccessRate:  successRate(total),
			AvgTps:       avgTps(total),
			Series:       series,
		})
	}

	return QueryResult{
		ModelName:    modelName,
		SeriesSchema: seriesSchema,
		Groups:       results,
	}
}

func bucketPoint(ts int64, value counters) BucketPoint {
	return BucketPoint{
		outcomeRates: rates(value),
		Ts:           ts,
		AvgTtftMs:    avg(value.ttftSumMs, value.ttftCount),
		AvgLatencyMs: avg(value.totalLatencyMs, value.requestCount),
		SuccessRate:  successRate(value),
		AvgTps:       avgTps(value),
	}
}

func rates(c counters) outcomeRates {
	rate := func(count, base int64) *float64 {
		if base <= 0 {
			return nil
		}
		v := math.Round(float64(count)*10000/float64(base)) / 100
		return &v
	}
	server := c.outcomeCount - c.cancelledCount
	return outcomeRates{CompleteRate: rate(c.completeCount, server), InterruptionRate: rate(c.interruptedCount, server), ClientCancelRate: rate(c.cancelledCount, c.outcomeCount)}
}

func avg(sum int64, count int64) int64 {
	if count <= 0 {
		return 0
	}
	return sum / count
}

func successRate(value counters) float64 {
	if value.requestCount <= 0 {
		return 0
	}
	return float64(value.successCount) / float64(value.requestCount) * 100
}

func avgTps(value counters) float64 {
	if value.outputTokens <= 0 || value.generationMs <= 0 {
		return 0
	}
	return float64(value.outputTokens) / (float64(value.generationMs) / 1000)
}
