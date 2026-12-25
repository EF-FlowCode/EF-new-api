package model

import (
	"fmt"
	"net/http/httptest"
	"testing"

	"eflow.local/new-api/common"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestResetStaleChannelMonitoringStatsMarksChannelsWithoutTraffic(t *testing.T) {
	db := useModelIntegrationTestDB(t, &ChannelMonitoringStat{})
	require.NoError(t, db.Create(&[]ChannelMonitoringStat{
		{GroupName: "vip", ChannelId: 1, AvailabilityRate: 99, CacheHitRate: 40, AvgResponseTime: 800, IsOnline: true, UpdatedAt: 100},
		{GroupName: "vip", ChannelId: 2, AvailabilityRate: 97, CacheHitRate: 30, IsOnline: true, UpdatedAt: 500},
		{GroupName: "other", ChannelId: 3, AvailabilityRate: 90, IsOnline: true, UpdatedAt: 100},
	}).Error)

	require.NoError(t, ResetStaleChannelMonitoringStats([]string{"vip"}, 400))

	var rows []ChannelMonitoringStat
	require.NoError(t, db.Order("channel_id").Find(&rows).Error)
	require.Equal(t, -1.0, rows[0].AvailabilityRate)
	require.Equal(t, -1.0, rows[0].CacheHitRate)
	require.False(t, rows[0].IsOnline)
	require.Zero(t, rows[0].AvgResponseTime)
	require.EqualValues(t, 100, rows[0].UpdatedAt, "updated_at keeps the last time data was seen")
	require.Equal(t, 97.0, rows[1].AvailabilityRate, "refreshed this cycle")
	require.Equal(t, 90.0, rows[2].AvailabilityRate, "unmonitored group untouched")
}

func TestAggregateLogsForMonitoringGroupsByChannelID(t *testing.T) {
	db := useModelIntegrationTestDB(t, &Log{})
	require.NoError(t, db.Create(&[]Log{
		{Type: LogTypeConsume, Group: "vip", ChannelId: 7, CreatedAt: 1000, UseTime: 2},
		{Type: LogTypeError, Group: "vip", ChannelId: 7, CreatedAt: 1000},
	}).Error)

	rows, err := AggregateLogsForMonitoring(900)
	require.NoError(t, err)
	require.Len(t, rows, 2)
	for _, row := range rows {
		require.Equal(t, 7, row.ChannelId)
	}
}

func TestGetMonitoringSuccessfulRequestIdsLooksUpOnlyGivenIds(t *testing.T) {
	db := useModelIntegrationTestDB(t, &Log{})
	require.NoError(t, db.Create(&[]Log{
		// 错误后重试成功
		{Type: LogTypeError, RequestId: "retried", CreatedAt: 1000},
		{Type: LogTypeConsume, RequestId: "retried", CreatedAt: 1001},
		// 错误后未成功
		{Type: LogTypeError, RequestId: "failed", CreatedAt: 1000},
		// 无 request_id 的错误和成功
		{Type: LogTypeError, RequestId: "", CreatedAt: 1000},
		{Type: LogTypeConsume, RequestId: "", CreatedAt: 1000},
		// 没出过错的成功请求：不在候选里，不该被查出来
		{Type: LogTypeConsume, RequestId: "never-failed", CreatedAt: 1000},
		// 成功落在窗口之外
		{Type: LogTypeError, RequestId: "stale", CreatedAt: 1000},
		{Type: LogTypeConsume, RequestId: "stale", CreatedAt: 800},
		// 同 ID 只有非消费类型的日志
		{Type: LogTypeError, RequestId: "refunded", CreatedAt: 1000},
		{Type: LogTypeRefund, RequestId: "refunded", CreatedAt: 1001},
	}).Error)

	got, err := GetMonitoringSuccessfulRequestIds(900, []string{"retried", "failed", "", "stale", "refunded", "retried"})
	require.NoError(t, err)
	require.Equal(t, map[string]struct{}{"retried": {}}, got)

	empty, err := GetMonitoringSuccessfulRequestIds(900, []string{"", ""})
	require.NoError(t, err)
	require.Empty(t, empty, "empty request ids are never looked up")

	none, err := GetMonitoringSuccessfulRequestIds(900, nil)
	require.NoError(t, err)
	require.Empty(t, none)
}

func TestGetMonitoringSuccessfulRequestIdsCrossesBatches(t *testing.T) {
	db := useModelIntegrationTestDB(t, &Log{})
	total := monitoringRequestIdBatchSize*2 + 7
	ids := make([]string, 0, total)
	logs := make([]Log, 0, total)
	want := make(map[string]struct{})
	for i := range total {
		id := fmt.Sprintf("req-%04d", i)
		ids = append(ids, id)
		// 每三个成功一个，外加最后一批的最后一个，保证三批都有命中。
		if i%3 == 0 || i == total-1 {
			logs = append(logs, Log{Type: LogTypeConsume, RequestId: id, CreatedAt: 1000})
			want[id] = struct{}{}
		}
	}
	require.NoError(t, db.CreateInBatches(&logs, 200).Error)

	got, err := GetMonitoringSuccessfulRequestIds(900, ids)
	require.NoError(t, err)
	require.Equal(t, want, got)
}

func TestConsumeMonitoringRecordedWhenConsumeLogDisabled(t *testing.T) {
	useModelIntegrationTestDB(t, &Log{}, &User{})
	require.NoError(t, common.UpdateFeatureSettings(map[string]string{"LogConsumeEnabled": "false"}))
	prevHook := common.GroupMonitoringHook
	t.Cleanup(func() { common.GroupMonitoringHook = prevHook })
	var successes int
	common.GroupMonitoringHook = func(group string, channelId int, isSuccess bool, _, _, _, _ int, _ string, _ int, _ string, _ bool) {
		if isSuccess && group == "vip" && channelId == 9 {
			successes++
		}
	}

	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	RecordConsumeLog(c, 1, RecordConsumeLogParams{Group: "vip", ChannelId: 9, ModelName: "m"})
	require.Equal(t, 1, successes)
	var count int64
	require.NoError(t, LOG_DB.Model(&Log{}).Count(&count).Error)
	require.Zero(t, count, "consume log stays disabled")
}

// eflow: 消费日志 other 里的「已送达后中断」标记原样交给分组监控，仍按成功记。
func TestConsumeMonitoringPassesInterruptedAfterOutput(t *testing.T) {
	useModelIntegrationTestDB(t, &Log{}, &User{})
	require.NoError(t, common.UpdateFeatureSettings(map[string]string{"LogConsumeEnabled": "false"}))
	prevHook := common.GroupMonitoringHook
	t.Cleanup(func() { common.GroupMonitoringHook = prevHook })
	var got []bool
	common.GroupMonitoringHook = func(_ string, _ int, isSuccess bool, _, _, _, _ int, _ string, _ int, _ string, interrupted bool) {
		require.True(t, isSuccess)
		got = append(got, interrupted)
	}

	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	RecordConsumeLog(c, 1, RecordConsumeLogParams{Group: "vip", ChannelId: 9, ModelName: "m", Other: map[string]any{common.LogOtherStreamInterruptedAfterOutput: true}})
	RecordConsumeLog(c, 1, RecordConsumeLogParams{Group: "vip", ChannelId: 9, ModelName: "m", Other: map[string]any{}})
	require.Equal(t, []bool{true, false}, got)
}
