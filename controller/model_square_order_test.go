package controller

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"eflow.local/new-api/common"
	"eflow.local/new-api/constant"
	"eflow.local/new-api/model"
	"eflow.local/new-api/setting"
	"eflow.local/new-api/setting/config"
	"eflow.local/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func restoreModelSquareSetting(t *testing.T) {
	t.Helper()
	previous := operation_setting.GetModelSquareSetting()
	previousDataExport := common.GetFeatureSettings().DataExportEnabled
	previousGroups := setting.UserUsableGroups2JSONString()
	common.OptionMapRWMutex.Lock()
	previousOptionMap := common.OptionMap
	common.OptionMap = map[string]string{}
	common.OptionMapRWMutex.Unlock()
	t.Cleanup(func() {
		common.OptionMapRWMutex.Lock()
		common.OptionMap = previousOptionMap
		common.OptionMapRWMutex.Unlock()
		models, err := common.Marshal(previous.SortModels)
		require.NoError(t, err)
		_, err = config.GlobalConfig.Update("model_square_setting", map[string]string{
			"sort_mode":   previous.SortMode,
			"sort_metric": previous.SortMetric,
			"sort_days":   strconv.Itoa(previous.SortDays),
			"sort_models": string(models),
		})
		require.NoError(t, err)
		require.NoError(t, common.UpdateFeatureSettings(map[string]string{"DataExportEnabled": strconv.FormatBool(previousDataExport)}))
		require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(previousGroups))
		model.InvalidatePricingCache()
	})
}

func requestPricingModelOrder(t *testing.T) map[string][]string {
	t.Helper()
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/api/pricing", nil)
	GetPricing(ctx)
	require.Equal(t, http.StatusOK, recorder.Code)
	var response struct {
		ModelOrder map[string][]string `json:"model_order"`
	}
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &response))
	return response.ModelOrder
}

// 公开的定价接口只带可见模型的名次顺序：私有分组的模型即使被置顶、用量最高也不出现，
// 也不带任何用量数值；后台预览接口则列出所有分组的模型。
func TestModelSquareOrderFollowsSavedSettingAndVisibleGroups(t *testing.T) {
	restoreModelSquareSetting(t)
	db := setupModelListControllerTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.Option{}, &model.QuotaData{}, &model.PerfMetric{}))
	require.NoError(t, db.Create(&model.Channel{Id: 1, Name: "square", Status: common.ChannelStatusEnabled, Type: constant.ChannelTypeOpenAI}).Error)
	require.NoError(t, model.UpdateOption("model_square_setting.sort_days", "1"))
	require.NoError(t, common.UpdateFeatureSettings(map[string]string{"DataExportEnabled": "false"}))
	require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(`{"default":"Public"}`))

	vendor := model.Vendor{Name: "Acme", Icon: "Acme.Color"}
	require.NoError(t, db.Create(&vendor).Error)
	require.NoError(t, db.Create(&model.Model{ModelName: "zz-square-vip-only", Icon: "Vip.Color", VendorID: vendor.Id, Status: 1}).Error)
	require.NoError(t, db.Create(&[]model.Ability{
		{Model: "zz-square-alpha", Group: "default", ChannelId: 1, Enabled: true},
		{Model: "zz-square-gamma", Group: "default", ChannelId: 1, Enabled: true},
		{Model: "zz-square-vip-only", Group: "vip", ChannelId: 1, Enabled: true},
	}).Error)
	model.InvalidatePricingCache()

	manual := []string{"zz-square-gamma", "zz-square-alpha"}
	for _, step := range []struct {
		key, value string
		rejected   bool
		want       []string
	}{
		{key: "model_square_setting.sort_models", value: `[]`, want: []string{}},
		{key: "model_square_setting.sort_models", value: `["zz-square-gamma","zz-square-vip-only","zz-square-alpha","zz-square-gamma"]`, want: manual},
		{key: "model_square_setting.sort_mode", value: "random", rejected: true, want: manual},
		{key: "model_square_setting.sort_metric", value: "cost", rejected: true, want: manual},
		{key: "model_square_setting.sort_days", value: "3", rejected: true, want: manual},
		{key: "model_square_setting.sort_models", value: `"zz-square-gamma"`, rejected: true, want: manual},
	} {
		err := model.UpdateOption(step.key, step.value)
		if step.rejected {
			require.Error(t, err, step.key)
		} else {
			require.NoError(t, err, step.key)
		}
		assert.Equal(t, map[string][]string{"recommended": step.want, "requests": {}, "tokens": {}}, requestPricingModelOrder(t), step.key)
	}

	// 按用量排序：vip-only 用量最高，但访问者看不到 vip 分组，不能出现在任何顺序里。
	require.NoError(t, common.UpdateFeatureSettings(map[string]string{"DataExportEnabled": "true"}))
	require.NoError(t, model.UpdateOption("model_square_setting.sort_mode", "mixed"))
	require.NoError(t, model.UpdateOption("model_square_setting.sort_days", "7"))
	require.NoError(t, model.UpdateOption("model_square_setting.sort_models", `["zz-square-vip-only","zz-square-gamma"]`))
	now := time.Now().Unix()
	// 公开排序只读分组性能记录，Root 预览仍读取 quota_data。
	require.NoError(t, db.Create(&[]model.PerfMetric{
		{ModelName: "zz-square-alpha", Group: "default", BucketTs: now - 3600, RequestCount: 5, OutputTokens: 100},
		{ModelName: "zz-square-gamma", Group: "vip", BucketTs: now - 3600, RequestCount: 800, OutputTokens: 80000},
		{ModelName: "zz-square-vip-only", Group: "vip", BucketTs: now - 3600, RequestCount: 900, OutputTokens: 90000},
	}).Error)
	require.NoError(t, db.Create(&[]model.QuotaData{
		{UserID: 1, Username: "a", ModelName: "zz-square-alpha", CreatedAt: now - 3600, Count: 3, TokenUsed: 100},
		{UserID: 2, Username: "b", ModelName: "zz-square-alpha", CreatedAt: now - 7200, Count: 2},
		{UserID: 1, Username: "a", ModelName: "zz-square-vip-only", CreatedAt: now - 3600, Count: 900, TokenUsed: 90000},
		{UserID: 1, Username: "a", ModelName: "zz-square-gamma", CreatedAt: now - 8*24*3600, Count: 9, TokenUsed: 900},
		{UserID: 1, Username: "a", ModelName: "", CreatedAt: now - 3600, Count: 4, TokenUsed: 40},
	}).Error)
	// 其它测试或上一步可能留下了用量缓存，这里直接校验查询与带缓存的结果。
	totals, err := model.GetModelUsageTotals(now-7*24*3600, now)
	require.NoError(t, err)
	assert.ElementsMatch(t, []model.ModelUsageTotal{
		{ModelName: "zz-square-alpha", Requests: 5, Tokens: 100},
		{ModelName: "zz-square-vip-only", Requests: 900, Tokens: 90000},
	}, totals)

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/api/pricing", nil)
	GetPricing(ctx)
	require.Equal(t, http.StatusOK, recorder.Code)
	body := recorder.Body.String()
	var response struct {
		ModelOrder map[string][]string `json:"model_order"`
	}
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &response))
	for sortName, names := range response.ModelOrder {
		assert.NotContains(t, names, "zz-square-vip-only", sortName)
	}
	assert.NotContains(t, body, "zz-square-vip-only")
	assert.Equal(t, []string{"zz-square-gamma", "zz-square-alpha"}, response.ModelOrder["recommended"])
	assert.Equal(t, []string{"zz-square-alpha"}, response.ModelOrder["requests"])
	assert.Equal(t, []string{"zz-square-alpha"}, response.ModelOrder["tokens"])

	// 后台预览接口（Root）列出所有分组的模型。
	recorder = httptest.NewRecorder()
	ctx, _ = gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/api/models/square_usage?days=7", nil)
	GetModelSquareUsage(ctx)
	require.Equal(t, http.StatusOK, recorder.Code)
	var usageResponse struct {
		Success bool               `json:"success"`
		Data    []modelSquareUsage `json:"data"`
	}
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &usageResponse))
	require.True(t, usageResponse.Success)
	names := make([]string, 0, len(usageResponse.Data))
	for _, row := range usageResponse.Data {
		names = append(names, row.ModelName)
		if row.ModelName == "zz-square-vip-only" {
			assert.Equal(t, "Acme", row.VendorName)
			assert.Equal(t, "Acme.Color", row.VendorIcon)
		}
	}
	assert.Subset(t, names, []string{"zz-square-alpha", "zz-square-gamma", "zz-square-vip-only"})

	recorder = httptest.NewRecorder()
	ctx, _ = gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/api/models/square_usage?days=3", nil)
	GetModelSquareUsage(ctx)
	assert.Equal(t, http.StatusBadRequest, recorder.Code)
}
