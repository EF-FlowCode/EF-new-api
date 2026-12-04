package service

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"eflow.local/new-api/common"
	perfmetrics "eflow.local/new-api/pkg/perf_metrics"
)

// eflow: 分组状态页按模型显示缓存命中率。计数跟分组命中率走同一条 Redis 管道
// （RecordMonitoringMetric，同样的排除规则与 Anthropic 口径），不落库、不改表结构：
// 每小时每分组一个 hash，字段 "ct:<模型>" / "pt:<模型>"，TTL 覆盖 24 小时窗口。
const (
	modelCacheBucketSeconds int64 = 3600
	modelCacheTTL                 = 26 * time.Hour
)

func modelCacheKey(bucketTs int64, group string) string {
	return fmt.Sprintf("gm:mc:%d:%s", bucketTs, group)
}

func modelCacheField(kind, modelName string) string {
	return kind + ":" + modelName
}

type modelCacheTotals struct {
	cacheTokens  int64
	promptTokens int64
}

// FillModelCacheHitRates 把 Redis 里近 24 小时（与 result 的窗口对齐到整点）的按模型
// 输入/缓存 token 汇总成命中率，写进 result 中已有的模型行；没有样本或 Redis 不可用时保持 -1。
func FillModelCacheHitRates(ctx context.Context, result *perfmetrics.MonitoringModelsResult) {
	if result == nil || !common.RedisEnabled || common.RDB == nil || len(result.Groups) == 0 {
		return
	}
	first := result.StartTime - result.StartTime%modelCacheBucketSeconds
	groups := make([]string, 0, len(result.Groups)*25)
	keys := make([]string, 0, len(result.Groups)*25)
	for group := range result.Groups {
		for ts := first; ts <= result.EndTime; ts += modelCacheBucketSeconds {
			groups = append(groups, group)
			keys = append(keys, modelCacheKey(ts, group))
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	totals := map[string]map[string]*modelCacheTotals{}
	// 读失败或桶不存在按「没有数据」处理，与分组聚合一致。
	for i, vals := range hgetAllMonitoringBuckets(ctx, keys) {
		for field, raw := range vals {
			kind, modelName, ok := strings.Cut(field, ":")
			if !ok || modelName == "" {
				continue
			}
			n, err := strconv.ParseInt(raw, 10, 64)
			if err != nil {
				continue
			}
			group := groups[i]
			if totals[group] == nil {
				totals[group] = map[string]*modelCacheTotals{}
			}
			t := totals[group][modelName]
			if t == nil {
				t = &modelCacheTotals{}
				totals[group][modelName] = t
			}
			switch kind {
			case "ct":
				t.cacheTokens += n
			case "pt":
				t.promptTokens += n
			}
		}
	}
	for group, models := range result.Groups {
		for i := range models {
			models[i].CacheHitRate = modelCacheHitRate(totals[group][models[i].ModelName])
		}
	}
}

func modelCacheHitRate(t *modelCacheTotals) float64 {
	if t == nil || t.promptTokens <= 0 {
		return -1
	}
	rate := float64(t.cacheTokens) / float64(t.promptTokens) * 100
	return math.Round(min(rate, 100)*100) / 100
}
