package controller

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"eflow.local/new-api/common"
	"eflow.local/new-api/model"
	perfmetrics "eflow.local/new-api/pkg/perf_metrics"
	"eflow.local/new-api/setting"
	"eflow.local/new-api/setting/config"
	"eflow.local/new-api/setting/ratio_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func perfSummaryFor(t *testing.T, handler gin.HandlerFunc, userID int, region string) perfmetrics.SummaryAllResult {
	t.Helper()
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/api/perf-metrics/summary", nil)
	if region != "" {
		ctx.Request.Header.Set("CF-IPCountry", region)
	}
	if userID > 0 {
		ctx.Set("id", userID)
	}
	handler(ctx)
	require.Equal(t, http.StatusOK, recorder.Code)
	var response struct {
		Success bool                         `json:"success"`
		Data    perfmetrics.SummaryAllResult `json:"data"`
	}
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &response))
	require.True(t, response.Success)
	return response.Data
}

func perfSummaryModels(result perfmetrics.SummaryAllResult) map[string]perfmetrics.ModelSummary {
	byName := make(map[string]perfmetrics.ModelSummary, len(result.Models))
	for _, item := range result.Models {
		byName[item.ModelName] = item
	}
	return byName
}

// 回归（上游 8542c9d64）：公开的性能汇总只汇总访问者可用的分组，私有分组独有的模型名和性能
// 不能经模型广场 / 排行榜 / 仪表盘泄露；可见规则与性能明细相同（用户分组 + 附加等级 + 地区规则）。
// 管理员走独立的全站接口。
func TestPerfMetricsSummaryOnlyCoversVisitorGroups(t *testing.T) {
	originalUsableGroups := setting.UserUsableGroups2JSONString()
	originalGroupRatio := ratio_setting.GroupRatio2JSONString()
	saved := map[string]string{}
	require.NoError(t, config.GlobalConfig.SaveToDB(func(key, value string) error {
		if strings.HasPrefix(key, "group_ratio_setting.") || strings.HasPrefix(key, "web_group_setting.") {
			saved[key] = value
		}
		return nil
	}))
	t.Cleanup(func() {
		require.NoError(t, config.GlobalConfig.LoadFromDB(saved))
		require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(originalUsableGroups))
		require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(originalGroupRatio))
	})
	require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(`{"default":"Public"}`))
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"default":1,"internal":2}`))
	require.NoError(t, config.GlobalConfig.LoadFromDB(map[string]string{
		"group_ratio_setting.group_special_usable_group": `{"internal":{"+:internal":"Internal"}}`,
	}))

	db := setupModelListControllerTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.PerfMetric{}))
	require.NoError(t, db.Create(&[]model.User{
		{Id: 2001, Username: "perf-member", Password: "password", AffCode: "perf01", Group: "default", Status: common.UserStatusEnabled},
		{Id: 2002, Username: "perf-insider", Password: "password", AffCode: "perf02", Group: "default", Status: common.UserStatusEnabled,
			AdditionalCustomerTiers: model.NewGroupList([]string{"internal"})},
	}).Error)
	ts := time.Now().Add(-time.Hour).Unix()
	require.NoError(t, db.Create(&[]model.PerfMetric{
		{ModelName: "zz-perf-shared", Group: "default", BucketTs: ts, RequestCount: 1, SuccessCount: 1, TotalLatencyMs: 100},
		{ModelName: "zz-perf-shared", Group: "internal", BucketTs: ts, RequestCount: 1, TotalLatencyMs: 100},
		{ModelName: "zz-perf-private", Group: "internal", BucketTs: ts, RequestCount: 1, SuccessCount: 1, TotalLatencyMs: 100},
	}).Error)
	// 历史行没有终态计数。两次刷新只能累加新样本，不能用旧成功数填补。
	for _, sample := range []model.PerfMetric{
		{ModelName: "zz-perf-shared", Group: "default", BucketTs: ts, OutcomeCount: 1, CompleteCount: 1, RequestCount: 1, SuccessCount: 1},
		{ModelName: "zz-perf-shared", Group: "default", BucketTs: ts, OutcomeCount: 1, CancelledCount: 1},
		{ModelName: "zz-perf-shared", Group: "internal", BucketTs: ts, OutcomeCount: 1, InterruptedCount: 1, RequestCount: 1},
	} {
		require.NoError(t, model.UpsertPerfMetric(&sample))
	}

	// 匿名访客与普通用户：看不到私有分组独有的模型，共享模型只按公开分组计算。
	for _, userID := range []int{0, 2001} {
		models := perfSummaryModels(perfSummaryFor(t, GetPerfMetricsSummary, userID, ""))
		assert.NotContains(t, models, "zz-perf-private", "user %d", userID)
		require.Contains(t, models, "zz-perf-shared", "user %d", userID)
		assert.Equal(t, 100.0, models["zz-perf-shared"].SuccessRate, "user %d", userID)
		require.Equal(t, 100.0, *models["zz-perf-shared"].CompleteRate)
		require.Equal(t, 50.0, *models["zz-perf-shared"].ClientCancelRate)
		require.Equal(t, 0.0, *models["zz-perf-shared"].InterruptionRate)
	}

	// 附加等级带来的私有分组照常可见。
	insider := perfSummaryModels(perfSummaryFor(t, GetPerfMetricsSummary, 2002, ""))
	assert.Contains(t, insider, "zz-perf-private")
	assert.Equal(t, 50.0, insider["zz-perf-shared"].SuccessRate)
	require.Nil(t, insider["zz-perf-private"].CompleteRate)
	require.Equal(t, 50.0, *insider["zz-perf-shared"].InterruptionRate)
	require.Equal(t, 33.33, *insider["zz-perf-shared"].ClientCancelRate)

	// 地区规则同样收窄汇总范围。
	require.NoError(t, config.GlobalConfig.LoadFromDB(map[string]string{
		"web_group_setting.enabled": "true",
		"web_group_setting.rules":   `{"CN":{"allowed_groups":["default"]}}`,
	}))
	regional := perfSummaryModels(perfSummaryFor(t, GetPerfMetricsSummary, 2002, "CN"))
	assert.NotContains(t, regional, "zz-perf-private")
	assert.Contains(t, perfSummaryModels(perfSummaryFor(t, GetPerfMetricsSummary, 2002, "US")), "zz-perf-private")

	// 管理员全站接口：全部分组。
	dashboard := perfSummaryModels(perfSummaryFor(t, GetDashboardPerfMetricsSummary, 0, ""))
	assert.Contains(t, dashboard, "zz-perf-private")
	assert.Equal(t, 50.0, dashboard["zz-perf-shared"].SuccessRate)

	// 没有任何可用分组时汇总为空，不能退化成全站。
	require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(`{}`))
	assert.Empty(t, perfSummaryFor(t, GetPerfMetricsSummary, 0, "").Models)
}

func TestFilterPricingByUsableGroupsTrimsGroupsBesideAll(t *testing.T) {
	pricing := []model.Pricing{
		{ModelName: "wildcard", EnableGroup: []string{"all", "internal", "default"}},
		{ModelName: "private-only", EnableGroup: []string{"internal"}},
		{ModelName: "shared", EnableGroup: []string{"default", "internal"}},
	}
	filtered := pricingByModelName(filterPricingByUsableGroups(pricing, map[string]string{"default": "Public"}))
	assert.Equal(t, []string{"all", "default"}, filtered["wildcard"].EnableGroup)
	assert.Equal(t, []string{"default"}, filtered["shared"].EnableGroup)
	assert.NotContains(t, filtered, "private-only")
	// 共享缓存里的原切片不能被改写。
	assert.Equal(t, []string{"all", "internal", "default"}, pricing[0].EnableGroup)
}
