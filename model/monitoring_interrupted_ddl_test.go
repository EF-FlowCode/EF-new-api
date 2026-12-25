package model

import (
	"testing"

	"eflow.local/new-api/internal/testdb"
	"github.com/stretchr/testify/require"
)

// eflow: 分组监控两张统计表新增 interrupted_after_output（「已送达后中断」计数）。蓝绿发布不能在
// 迁移里改表结构，所以发布前用 ops/scripts/online-ddl-monitoring-interrupted.sh 在线预建（INSTANT）。
// 本用例锁定手动 DDL 与模型定义一致：建好后 AutoMigrate 不改变表结构。
// 注：GORM 每次都会对 availability_rate（decimal(8,4) DEFAULT -1）发一句等值的 MODIFY，这是既有
// 行为、结构不变，发布门禁比较的也是迁移前后的实际结构，所以这里比较 SHOW CREATE TABLE 而不是语句。
func TestMonitoringInterruptedAfterOutputManualDDLLeavesSchemaUnchanged(t *testing.T) {
	db := testdb.OpenMySQL8(t, &ChannelMonitoringStat{}, &GroupMonitoringStat{})
	tables := []string{"channel_monitoring_stats", "group_monitoring_stats"}
	showCreate := func(table string) string {
		var name, ddl string
		require.NoError(t, db.Raw("SHOW CREATE TABLE "+table).Row().Scan(&name, &ddl))
		return ddl
	}
	for _, table := range tables {
		// 模拟线上旧表：去掉新列。
		require.NoError(t, db.Exec("ALTER TABLE "+table+" DROP COLUMN interrupted_after_output").Error)
		// 与 ops/scripts/online-ddl-monitoring-interrupted.sh 的线上 DDL 完全一致。
		require.NoError(t, db.Exec("ALTER TABLE "+table+" ADD COLUMN interrupted_after_output BIGINT DEFAULT 0, ALGORITHM=INSTANT").Error)
	}
	before := map[string]string{}
	for _, table := range tables {
		before[table] = showCreate(table)
	}

	require.NoError(t, db.AutoMigrate(&ChannelMonitoringStat{}, &GroupMonitoringStat{}))
	for _, table := range tables {
		require.Equal(t, before[table], showCreate(table), "AutoMigrate changed %s after the manual DDL", table)
	}
}
