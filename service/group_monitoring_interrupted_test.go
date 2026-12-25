package service

import (
	"fmt"
	"testing"
	"time"

	"eflow.local/new-api/internal/testdb"
	"eflow.local/new-api/model"
	"eflow.local/new-api/setting/operation_setting"
	"github.com/stretchr/testify/require"
)

// eflow 自加：已送达后中断、按已交付部分结算的流在分组监控里单独计数，只计数不算失败。
func TestMonitoringCountsStreamsInterruptedAfterOutput(t *testing.T) {
	db := testdb.OpenMySQL8(t, &model.Log{}, &model.ChannelMonitoringStat{}, &model.GroupMonitoringStat{}, &model.MonitoringHistory{})
	oldDB, oldLogDB := model.DB, model.LOG_DB
	model.DB, model.LOG_DB = db, db
	t.Cleanup(func() { model.DB, model.LOG_DB = oldDB, oldLogDB })
	server := useMonitoringRefreshRedis(t)
	monitoredGroupsMu.Lock()
	previous := monitoredGroupsCache
	monitoredGroupsCache = map[string]struct{}{"vip": {}}
	monitoredGroupsMu.Unlock()
	t.Cleanup(func() {
		monitoredGroupsMu.Lock()
		monitoredGroupsCache = previous
		monitoredGroupsMu.Unlock()
	})

	// 写入：两次正常成功、两次已送达后中断（仍是成功），一次失败；失败带的中断标记被忽略。
	recordMonitoringMetric("vip", 1, true, 100, 0, 1000, 300, "m", 0, "", false)
	recordMonitoringMetric("vip", 1, true, 100, 0, 1000, 300, "m", 0, "", false)
	recordMonitoringMetric("vip", 1, true, 100, 0, 1000, 300, "m", 0, "", true)
	recordMonitoringMetric("vip", 2, true, 100, 0, 1000, 300, "m", 0, "", true)
	recordMonitoringMetric("vip", 2, false, 0, 0, 1000, 0, "m", 500, "boom", true)

	bucket := time.Now().Unix() / 60 * 60
	require.Equal(t, "1", server.HGet(fmt.Sprintf("gm:b:%d:vip:1", bucket), "ia"))
	require.Equal(t, "3", server.HGet(fmt.Sprintf("gm:b:%d:vip:1", bucket), "s"), "中断的请求仍计入成功")
	require.Equal(t, "1", server.HGet(fmt.Sprintf("gm:b:%d:vip:2", bucket), "ia"))
	require.Equal(t, "1", server.HGet(fmt.Sprintf("gm:b:%d:vip:2", bucket), "s"))

	// 聚合：错误从 logs 现算，这里 logs 为空，可用率只由成功决定，中断计数单独汇总。
	runRedisAggregation(operation_setting.GroupMonitoringSetting{
		MonitoringGroups:          []string{"vip"},
		AvailabilityPeriodMinutes: 60,
		CacheHitPeriodMinutes:     60,
	})

	var stats []model.ChannelMonitoringStat
	require.NoError(t, db.Order("channel_id").Find(&stats).Error)
	require.Len(t, stats, 2)
	require.Equal(t, int64(1), stats[0].InterruptedAfterOutput)
	require.Equal(t, 100.0, stats[0].AvailabilityRate, "中断不扣可用率")
	require.Equal(t, int64(1), stats[1].InterruptedAfterOutput)

	var group model.GroupMonitoringStat
	require.NoError(t, db.Where("group_name = ?", "vip").First(&group).Error)
	require.Equal(t, int64(2), group.InterruptedAfterOutput)
	require.Equal(t, 100.0, group.AvailabilityRate)

	// 下一轮窗口内没有数据的渠道被置为「无数据」时，中断计数也清零。
	server.FlushAll()
	time.Sleep(1100 * time.Millisecond)
	runRedisAggregation(operation_setting.GroupMonitoringSetting{
		MonitoringGroups:          []string{"vip"},
		AvailabilityPeriodMinutes: 60,
		CacheHitPeriodMinutes:     60,
	})
	require.NoError(t, db.Order("channel_id").Find(&stats).Error)
	for _, stat := range stats {
		require.Zero(t, stat.InterruptedAfterOutput)
	}
	require.NoError(t, db.Where("group_name = ?", "vip").First(&group).Error)
	require.Zero(t, group.InterruptedAfterOutput)
}
