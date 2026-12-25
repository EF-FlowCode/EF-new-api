package model

import (
	"encoding/json"
	"net/http/httptest"
	"strconv"
	"testing"

	"eflow.local/new-api/common"
	"eflow.local/new-api/internal/testdb"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// eflow: 新日志在 other.content_parts 存结构化正文（控制台按查看者语言显示），content 列
// 照旧写原文；不带 parts 的写入与历史行保持原样。
func TestLogContentPartsStoredBesideContent(t *testing.T) {
	db := testdb.OpenMySQL8(t, &Log{}, &User{})
	oldDB, oldLogDB, oldRedis := DB, LOG_DB, common.RedisEnabled
	settings := common.GetFeatureSettings()
	DB, LOG_DB, common.RedisEnabled = db, db, false
	require.NoError(t, common.UpdateFeatureSettings(map[string]string{"LogConsumeEnabled": "true", "DataExportEnabled": "false"}))
	t.Cleanup(func() {
		DB, LOG_DB, common.RedisEnabled = oldDB, oldLogDB, oldRedis
		require.NoError(t, common.UpdateFeatureSettings(map[string]string{
			"LogConsumeEnabled": strconv.FormatBool(settings.LogConsumeEnabled),
			"DataExportEnabled": strconv.FormatBool(settings.DataExportEnabled),
		}))
	})
	user := User{Username: "log-content-parts", Setting: "{}"}
	require.NoError(t, db.Create(&user).Error)

	checkin := common.NewMessage("Daily check-in, received {{quota}}", map[string]any{"quota": "＄0.500000"})
	RecordLog(user.Id, LogTypeSystem, "用户签到，获得额度 ＄0.500000 额度", checkin)
	RecordLog(user.Id, LogTypeSystem, "plain")
	RecordLogWithAdminInfo(user.Id, LogTypeManage, "管理员增加用户额度 ＄1.000000 额度", map[string]any{"admin_id": 1},
		common.NewMessage("Administrator increased the user's quota by {{quota}}", map[string]any{"quota": "＄1.000000"}))
	RecordTopupLog(user.Id, "topup", "127.0.0.1", "fixture", "fixture", common.NewMessage("Model test"))
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Set("username", user.Username)
	callerOther := map[string]any{"model_ratio": 1.5}
	content, parts := JoinLogContent([]LogContentPart{
		LogPart("大小 1024x1024", "Size {{size}}", map[string]any{"size": "1024x1024"}),
		LogPart("生成数量 2", "Image count {{count}}", map[string]any{"count": 2}),
	}, ", ")
	RecordConsumeLog(c, user.Id, RecordConsumeLogParams{ModelName: "fixture", Quota: 7, Content: content, ContentParts: parts, Other: callerOther})
	RecordTaskBillingLog(RecordTaskBillingLogParams{UserId: user.Id, LogType: LogTypeRefund, Quota: 7, Content: "上游原文",
		ContentParts: []*common.Message{nil}, Other: map[string]any{"reason": "上游原文"}})

	require.NotContains(t, callerOther, LogOtherContentPartsKey, "the caller's other map must not be modified")

	var rows []Log
	require.NoError(t, db.Order("id").Find(&rows).Error)
	require.Len(t, rows, 6)
	wantContent := []string{"用户签到，获得额度 ＄0.500000 额度", "plain", "管理员增加用户额度 ＄1.000000 额度", "topup", "大小 1024x1024, 生成数量 2", "上游原文"}
	wantKeys := [][]string{{"Daily check-in, received {{quota}}"}, nil, {"Administrator increased the user's quota by {{quota}}"}, {"Model test"}, {"Size {{size}}", "Image count {{count}}"}, nil}
	for i, row := range rows {
		require.Equal(t, wantContent[i], row.Content, "content keeps the stored text")
		public := row
		formatUserLogs([]*Log{&public}, 0)
		var visible struct {
			ContentParts []common.Message `json:"content_parts"`
		}
		if public.Other != "" {
			require.NoError(t, json.Unmarshal([]byte(public.Other), &visible))
		}
		var keys []string
		for _, part := range visible.ContentParts {
			keys = append(keys, part.Key)
		}
		require.Equal(t, wantKeys[i], keys, "row %d: users see the structured content", i)
	}
	require.Empty(t, rows[1].Other, "a log without parts keeps an empty other")
	var consume struct {
		ContentParts []common.Message `json:"content_parts"`
		ModelRatio   float64          `json:"model_ratio"`
	}
	require.NoError(t, json.Unmarshal([]byte(rows[4].Other), &consume))
	require.Equal(t, 1.5, consume.ModelRatio)
	require.Equal(t, map[string]any{"count": float64(2)}, consume.ContentParts[1].Params)
}
