package model

import (
	"strings"
	"testing"

	"eflow.local/new-api/internal/testdb"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func assertLogIndexColumns(t *testing.T, indexName string, expected []string) {
	t.Helper()
	db := useModelIntegrationTestDB(t, &Log{})
	var columns []string
	err := db.Raw(
		`SELECT COLUMN_NAME FROM information_schema.statistics
		 WHERE table_schema = DATABASE() AND table_name = ? AND index_name = ?
		 ORDER BY SEQ_IN_INDEX`,
		"logs", indexName,
	).Pluck("COLUMN_NAME", &columns).Error
	require.NoError(t, err)
	require.Equal(t, expected, columns)
}

func TestLogHasUserTimeOrderIndex(t *testing.T) {
	assertLogIndexColumns(t, "idx_logs_user_created_id", []string{"user_id", "created_at", "id"})
}

func TestLogHasModelTimeIndex(t *testing.T) {
	assertLogIndexColumns(t, "idx_logs_model_created_at", []string{"model_name", "created_at"})
}

func TestLogHasExportOrderIndexes(t *testing.T) {
	assertLogIndexColumns(t, "idx_logs_channel_created_id", []string{"channel_id", "created_at", "id"})
	assertLogIndexColumns(t, "idx_logs_group_created_id", []string{"group", "created_at", "id"})
	// 日志列表按渠道、分组筛选后 ORDER BY id DESC 靠单列索引免排序，不能被联合索引取代。
	assertLogIndexColumns(t, "idx_logs_channel_id", []string{"channel_id"})
	assertLogIndexColumns(t, "idx_logs_group", []string{"group"})
}

// logExportIndexesOnlineDDL 是线上预建导出索引的语句，与 ops/scripts/online-ddl-logs-export-indexes.sh 一致。
const logExportIndexesOnlineDDL = "ALTER TABLE logs ADD INDEX idx_logs_channel_created_id (channel_id, created_at, id), " +
	"ADD INDEX idx_logs_group_created_id (`group`, created_at, id), ALGORITHM=INPLACE, LOCK=NONE"

// eflow: 线上 logs 约 835 万行，导出用的两个联合索引要在发布前手动在线建。本用例锁定手动 DDL
// 与模型定义一致：建好后 AutoMigrate 不再发出 ALTER/CREATE，发布的 migrate 步骤不会再去改大表。
func TestLogExportIndexesManualDDLLeavesAutoMigrateNoOp(t *testing.T) {
	db := testdb.OpenMySQL8(t, &Log{})
	// 模拟线上旧表：去掉两个新索引。
	require.NoError(t, db.Exec("ALTER TABLE logs DROP INDEX idx_logs_channel_created_id, DROP INDEX idx_logs_group_created_id").Error)

	require.NoError(t, db.Exec(logExportIndexesOnlineDDL).Error)

	recorder := &ddlRecorder{Interface: logger.Discard}
	require.NoError(t, db.Session(&gorm.Session{Logger: recorder}).AutoMigrate(&Log{}))
	for _, statement := range recorder.statements {
		upper := strings.ToUpper(strings.TrimSpace(statement))
		require.False(t, strings.HasPrefix(upper, "ALTER") || strings.HasPrefix(upper, "CREATE"),
			"AutoMigrate issued DDL after the manual migration: %s", statement)
	}
}
