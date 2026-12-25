package service

import (
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"eflow.local/new-api/common"
	"eflow.local/new-api/internal/testdb"
	"eflow.local/new-api/model"
	"eflow.local/new-api/setting/config"
	"eflow.local/new-api/setting/operation_setting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setModelSquareSettingForTest(t *testing.T, setting operation_setting.ModelSquareSetting) {
	t.Helper()
	models, err := common.Marshal(setting.SortModels)
	require.NoError(t, err)
	_, err = config.GlobalConfig.Update("model_square_setting", map[string]string{
		"sort_mode":   setting.SortMode,
		"sort_metric": setting.SortMetric,
		"sort_days":   strconv.Itoa(setting.SortDays),
		"sort_models": string(models),
	})
	require.NoError(t, err)
}

func setDataExportForTest(t *testing.T, enabled bool) {
	t.Helper()
	require.NoError(t, common.UpdateFeatureSettings(map[string]string{"DataExportEnabled": strconv.FormatBool(enabled)}))
}

func resetModelUsageCache() {
	modelUsageCacheMu.Lock()
	modelUsageCache = map[int]modelUsageCacheItem{}
	modelUsageCacheMu.Unlock()
}

func keepModelSquareState(t *testing.T) {
	t.Helper()
	previousOrder := operation_setting.GetModelSquareSetting()
	previousDataExport := common.GetFeatureSettings().DataExportEnabled
	previousLoader := modelUsageLoader
	t.Cleanup(func() {
		setModelSquareSettingForTest(t, previousOrder)
		setDataExportForTest(t, previousDataExport)
		modelUsageLoader = previousLoader
		resetModelUsageCache()
	})
}

func TestBuildModelSquareOrder(t *testing.T) {
	keepModelSquareState(t)
	db := testdb.OpenMySQL8(t, &model.PerfMetric{})
	before := model.DB
	model.DB = db
	squareUsageCache.Lock()
	delete(squareUsageCache.byDays, 7)
	squareUsageCache.Unlock()
	t.Cleanup(func() {
		model.DB = before
		squareUsageCache.Lock()
		delete(squareUsageCache.byDays, 7)
		squareUsageCache.Unlock()
	})
	setModelSquareSettingForTest(t, operation_setting.ModelSquareSetting{SortMode: "mixed", SortMetric: "tokens", SortDays: 7, SortModels: []string{"missing", "pin", "pin"}})
	hour := time.Now().Add(-time.Hour).Unix()
	require.NoError(t, db.Create(&[]model.PerfMetric{
		{ModelName: "a", Group: "public", BucketTs: hour, RequestCount: 2, OutputTokens: 300},
		{ModelName: "a", Group: "private", BucketTs: hour, RequestCount: 100, OutputTokens: 600},
		{ModelName: "b", Group: "public", BucketTs: hour, RequestCount: 10, OutputTokens: 10},
		{ModelName: "a", Group: "public", BucketTs: hour - 8*86400, RequestCount: 200},
		{ModelName: "missing", Group: "private", BucketTs: hour, RequestCount: 400},
	}).Error)
	pricing := []model.Pricing{{ModelName: "a", EnableGroup: []string{"public"}}, {ModelName: "b", EnableGroup: []string{"public"}}, {ModelName: "pin", EnableGroup: []string{"public"}}}
	order := BuildModelSquareOrder(pricing)
	encoded, err := common.Marshal(order)
	require.NoError(t, err)
	assert.JSONEq(t, `{"recommended":["pin","b","a"],"requests":["b","a"],"tokens":["a","b"]}`, string(encoded))
	pricing[0].EnableGroup = append(pricing[0].EnableGroup, "private")
	assert.Equal(t, []string{"pin", "a", "b"}, BuildModelSquareOrder(pricing).Recommended)
	assert.Empty(t, BuildModelSquareOrder(nil).Requests)
}

// 缓存过期时并发请求只聚合一次 quota_data，之后在 TTL 内直接读缓存。
func TestModelUsageTotalsSharesOneLoad(t *testing.T) {
	keepModelSquareState(t)
	setDataExportForTest(t, true)
	resetModelUsageCache()

	var calls atomic.Int32
	release := make(chan struct{})
	modelUsageLoader = func(startTime int64, endTime int64) ([]model.ModelUsageTotal, error) {
		calls.Add(1)
		<-release
		return []model.ModelUsageTotal{{ModelName: "alpha", Requests: 1, Tokens: 2}}, nil
	}

	const callers = 8
	var wg sync.WaitGroup
	results := make([][]model.ModelUsageTotal, callers)
	for i := range callers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			totals, err := GetModelUsageTotals(7)
			assert.NoError(t, err)
			results[i] = totals
		}()
	}
	time.Sleep(50 * time.Millisecond)
	close(release)
	wg.Wait()

	assert.Equal(t, int32(1), calls.Load())
	for _, totals := range results {
		assert.Equal(t, []model.ModelUsageTotal{{ModelName: "alpha", Requests: 1, Tokens: 2}}, totals)
	}
	_, err := GetModelUsageTotals(7)
	require.NoError(t, err)
	assert.Equal(t, int32(1), calls.Load(), "cached within the TTL")

	// 不同统计窗口各自缓存。
	_, err = GetModelUsageTotals(30)
	require.NoError(t, err)
	assert.Equal(t, int32(2), calls.Load())
}

// 聚合里 panic 不能让进程退出，转成错误返回。
func TestModelUsageTotalsRecoversPanic(t *testing.T) {
	keepModelSquareState(t)
	setDataExportForTest(t, true)
	resetModelUsageCache()
	modelUsageLoader = func(startTime int64, endTime int64) ([]model.ModelUsageTotal, error) {
		panic("boom")
	}
	totals, err := GetModelUsageTotals(1)
	assert.Error(t, err)
	assert.Nil(t, totals)
}

func TestValidateModelSquareOption(t *testing.T) {
	for _, tc := range []struct {
		key, value string
		ok         bool
	}{
		{"model_square_setting.sort_mode", "manual", true},
		{"model_square_setting.sort_mode", "mixed", true},
		{"model_square_setting.sort_mode", "random", false},
		{"model_square_setting.sort_metric", "requests", true},
		{"model_square_setting.sort_metric", "cost", false},
		{"model_square_setting.sort_days", "30", true},
		{"model_square_setting.sort_days", "3", false},
		{"model_square_setting.sort_models", `["a","b"]`, true},
		{"model_square_setting.sort_models", `"a"`, false},
		{"model_square_setting.unknown", "x", false},
		{"OtherOption", "anything", true},
	} {
		err := operation_setting.ValidateModelSquareOption(tc.key, tc.value)
		if tc.ok {
			assert.NoError(t, err, tc.key+"="+tc.value)
		} else {
			assert.Error(t, err, tc.key+"="+tc.value)
		}
	}
}
