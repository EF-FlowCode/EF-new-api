package service

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"eflow.local/new-api/common"
	"eflow.local/new-api/model"
	"eflow.local/new-api/setting/operation_setting"

	"golang.org/x/sync/singleflight"
)

// 模型广场「推荐 / 请求最多 / Token 最多」排序（按上游 c27abf362 重写）。
//
// eflow 口径：公开的 /api/pricing 只带模型名的先后顺序，不带任何用量数值；
// 名次本身就是公开排行榜已经暴露的相对量。顺序里只出现调用方本来就能看到的
// 模型（传进来的是按可见分组过滤后的 pricing），私有分组的模型不会出现。

// ModelSquareOrder lists model names for the model square sorts. Models
// missing from a list follow it by name. It holds no usage figures.
type ModelSquareOrder struct {
	Recommended []string `json:"recommended"`
	Requests    []string `json:"requests"`
	Tokens      []string `json:"tokens"`
}

// eflow 删除了上游的 service/rankings.go（rankingCacheTTL 随之不存在），这里自定义。
// Root 预览用 quota_data，公开展示按 perf_metrics 的分组维度计算。两者都只缓存原始汇总。
const modelSquareUsageCacheTTL = 5 * time.Minute

type modelUsageCacheItem struct {
	expiresAt time.Time
	totals    []model.ModelUsageTotal
}

var (
	modelUsageCacheMu sync.Mutex
	modelUsageCache   = map[int]modelUsageCacheItem{}
	// 缓存过期时，同一统计窗口的并发请求（/api/pricing 访问量大）合并成一次聚合。
	modelUsageFlights singleflight.Group
	// 测试里可替换成桩。
	modelUsageLoader = model.GetModelUsageTotals
)

func cachedModelUsageTotals(days int, now time.Time) ([]model.ModelUsageTotal, bool) {
	modelUsageCacheMu.Lock()
	defer modelUsageCacheMu.Unlock()
	item, ok := modelUsageCache[days]
	if !ok || !now.Before(item.expiresAt) {
		return nil, false
	}
	return item.totals, true
}

// GetModelUsageTotals returns each model's usage over the last days, cached
// for a few minutes. Without dashboard data there is no usage.
func GetModelUsageTotals(days int) ([]model.ModelUsageTotal, error) {
	if !common.GetFeatureSettings().DataExportEnabled {
		return nil, nil
	}
	if totals, ok := cachedModelUsageTotals(days, time.Now()); ok {
		return totals, nil
	}
	value, err, _ := modelUsageFlights.Do(strconv.Itoa(days), func() (result any, err error) {
		// singleflight 有并发等待者时会在新 goroutine 里重新抛出 panic，gin 的 recovery
		// 接不住，整个进程会退出；这里转成普通错误（同 controller/model_ranking.go）。
		defer func() {
			if recovered := recover(); recovered != nil {
				common.SysError(fmt.Sprintf("model square usage panic: %v", recovered))
				result, err = nil, errors.New("model square usage failed")
			}
		}()
		now := time.Now()
		// 排队期间上一轮可能已经把缓存填上了。
		if totals, ok := cachedModelUsageTotals(days, now); ok {
			return totals, nil
		}
		totals, err := modelUsageLoader(now.AddDate(0, 0, -days).Unix(), now.Unix())
		if err != nil {
			return nil, err
		}
		modelUsageCacheMu.Lock()
		modelUsageCache[days] = modelUsageCacheItem{expiresAt: now.Add(modelSquareUsageCacheTTL), totals: totals}
		modelUsageCacheMu.Unlock()
		return totals, nil
	})
	if err != nil {
		return nil, err
	}
	totals, _ := value.([]model.ModelUsageTotal)
	return totals, nil
}

var squareUsageCache = struct {
	sync.Mutex
	byDays map[int]struct {
		expires time.Time
		rows    []model.ModelSquareGroupUsage
	}
}{byDays: make(map[int]struct {
	expires time.Time
	rows    []model.ModelSquareGroupUsage
})}

func squareUsage(days int) []model.ModelSquareGroupUsage {
	squareUsageCache.Lock()
	defer squareUsageCache.Unlock()
	now := time.Now()
	item := squareUsageCache.byDays[days]
	if item.expires.After(now) {
		return item.rows
	}
	rows, err := model.ModelSquareUsageByGroup(now.AddDate(0, 0, -days).Unix(), now.Unix())
	if err != nil {
		common.SysError("model square usage unavailable: " + err.Error())
		return nil
	}
	item.rows = rows
	item.expires = now.Add(modelSquareUsageCacheTTL)
	squareUsageCache.byDays[days] = item
	return rows
}

// The public order is pinned models, then recent request volume. Always
// reapply group visibility, even when aggregates come from a warm cache.
func BuildModelSquareOrder(pricing []model.Pricing) ModelSquareOrder {
	setting := operation_setting.GetModelSquareSetting()
	var rows []model.ModelSquareGroupUsage
	if len(pricing) > 0 {
		rows = squareUsage(setting.SortDays)
	}
	return modelSquareOrderForGroups(pricing, setting.SortModels, rows)
}

func modelSquareOrderForGroups(pricing []model.Pricing, pins []string, rows []model.ModelSquareGroupUsage) ModelSquareOrder {
	listed := make(map[string]struct{}, len(pricing))
	groups := make(map[string]map[string]bool, len(pricing))
	for _, item := range pricing {
		listed[item.ModelName] = struct{}{}
		groups[item.ModelName] = make(map[string]bool)
		for _, group := range item.EnableGroup {
			if group != "auto" && group != "all" && group != "" {
				groups[item.ModelName][group] = true
			}
		}
	}
	byModel := make(map[string]model.ModelUsageTotal)
	for _, row := range rows {
		if !groups[row.ModelName][row.Group] {
			continue
		}
		total := byModel[row.ModelName]
		total.ModelName = row.ModelName
		total.Requests += row.Requests
		total.Tokens += row.Tokens
		byModel[row.ModelName] = total
	}
	totals := make([]model.ModelUsageTotal, 0, len(byModel))
	for _, total := range byModel {
		totals = append(totals, total)
	}
	order := ModelSquareOrder{
		Requests:    modelNamesByUsage(totals, operation_setting.ModelSquareMetricRequests, listed),
		Tokens:      modelNamesByUsage(totals, operation_setting.ModelSquareMetricTokens, listed),
		Recommended: []string{},
	}
	seen := make(map[string]bool)
	for _, names := range [][]string{pins, order.Requests} {
		for _, name := range names {
			if _, ok := listed[name]; ok && !seen[name] {
				order.Recommended = append(order.Recommended, name)
				seen[name] = true
			}
		}
	}
	return order
}

// modelNamesByUsage lists the listed models that have usage of the metric,
// most used first and equal usage in byte order, as the web console does.
func modelNamesByUsage(totals []model.ModelUsageTotal, metric string, listed map[string]struct{}) []string {
	usage := make(map[string]int64, len(totals))
	names := make([]string, 0, len(totals))
	for _, total := range totals {
		value := total.Tokens
		if metric == operation_setting.ModelSquareMetricRequests {
			value = total.Requests
		}
		if _, ok := listed[total.ModelName]; ok && value > 0 {
			usage[total.ModelName] = value
			names = append(names, total.ModelName)
		}
	}
	slices.SortFunc(names, func(a, b string) int {
		return cmp.Or(cmp.Compare(usage[b], usage[a]), strings.Compare(a, b))
	})
	return names
}
