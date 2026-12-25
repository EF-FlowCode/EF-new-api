package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"eflow.local/new-api/common"
	"eflow.local/new-api/constant"
	"eflow.local/new-api/i18n"
	"eflow.local/new-api/internal/testdb"
	"eflow.local/new-api/model"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// 可用分组的渠道能力里（含已禁用渠道）都没有该模型时返回 404；配置了但没有可用渠道仍是 503
// （移植上游 50a976702）。
func TestDistributeModelNotConfiguredReturns404(t *testing.T) {
	gin.SetMode(gin.TestMode)
	require.NoError(t, i18n.Init())
	db := testdb.OpenMySQL8(t, &model.Channel{}, &model.Ability{})
	oldDB, oldCache := model.DB, common.MemoryCacheEnabled
	t.Cleanup(func() { model.DB, common.MemoryCacheEnabled = oldDB, oldCache })
	model.DB = db
	common.MemoryCacheEnabled = false

	disabled := model.Channel{Id: 71, Type: 1, Key: "test-only", Status: common.ChannelStatusManuallyDisabled, Models: "parked-model", Group: "default"}
	require.NoError(t, db.Create(&disabled).Error)
	require.NoError(t, disabled.AddAbilities(db))
	require.NoError(t, db.Model(&model.Ability{}).Where("channel_id = ?", 71).Update("enabled", false).Error)
	other := model.Channel{Id: 72, Type: 1, Key: "test-only", Status: common.ChannelStatusEnabled, Models: "vip-model", Group: "vip"}
	require.NoError(t, db.Create(&other).Error)
	require.NoError(t, other.AddAbilities(db))

	for _, tc := range []struct {
		name, model string
		status      int
		message     string
	}{
		{name: "model nowhere", model: "missing-model", status: http.StatusNotFound, message: "missing-model"},
		{name: "model only in a group the request cannot use", model: "vip-model", status: http.StatusNotFound, message: "vip-model"},
		{name: "model configured on a disabled channel", model: "parked-model", status: http.StatusServiceUnavailable, message: "default"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := gin.New()
			r.Use(func(c *gin.Context) {
				common.SetContextKey(c, constant.ContextKeyUsingGroup, "default")
			})
			r.POST("/v1/chat/completions", Distribute(), func(c *gin.Context) {
				t.Fatal("selection should fail before the relay handler")
			})
			req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"`+tc.model+`","messages":[]}`))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			require.Equal(t, tc.status, rec.Code, rec.Body.String())
			require.Contains(t, rec.Body.String(), "model_not_found")
			require.Contains(t, rec.Body.String(), tc.message)
		})
	}
}

func TestIsModelConfiguredForGroups(t *testing.T) {
	db := testdb.OpenMySQL8(t, &model.Channel{}, &model.Ability{})
	oldDB := model.DB
	t.Cleanup(func() { model.DB = oldDB })
	model.DB = db
	require.NoError(t, db.Create(&model.Ability{Group: "default", Model: "gpt-4-gizmo-*", ChannelId: 1, Enabled: false}).Error)

	ok, err := model.IsModelConfiguredForGroups([]string{"vip", "default"}, "gpt-4-gizmo-abc")
	require.NoError(t, err)
	require.True(t, ok, "归一名命中也算已配置，已禁用的能力也算")
	ok, err = model.IsModelConfiguredForGroups([]string{"vip"}, "gpt-4-gizmo-abc")
	require.NoError(t, err)
	require.False(t, ok)
	ok, err = model.IsModelConfiguredForGroups(nil, "gpt-4-gizmo-abc")
	require.NoError(t, err)
	require.False(t, ok)
}
