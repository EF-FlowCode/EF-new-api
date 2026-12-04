package model

import (
	"strings"
	"testing"

	"eflow.local/new-api/internal/testdb"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// 重启时 schema 未变，迁移不得再发出 DDL：MySQL 会把 decimal 默认值补齐小数位
// （-1 → -1.0000），比较不归一化时每次启动都会 ALTER 一遍监控表（上游 9a8674425 的 MySQL 部分）。
func TestMigrateDBIssuesNoDDLOnUnchangedRestart(t *testing.T) {
	plain := testdb.OpenMySQL8(t)
	sqlDB, err := plain.DB()
	require.NoError(t, err)
	// 与生产 openMySQLDB 相同的迁移 dialector，复用测试库连接。
	db, err := gorm.Open(mysqlMigrationDialector{mysql.Dialector{Config: &mysql.Config{Conn: sqlDB}}}, &gorm.Config{})
	require.NoError(t, err)
	oldDB, oldLogDB := DB, LOG_DB
	DB, LOG_DB = db, db
	t.Cleanup(func() { DB, LOG_DB = oldDB, oldLogDB })

	require.NoError(t, migrateDB(true))

	recorder := &ddlRecorder{Interface: logger.Discard}
	DB = db.Session(&gorm.Session{Logger: recorder})
	LOG_DB = DB
	require.NoError(t, migrateDB(true))
	require.NoError(t, migrateLOGDB())

	var ddl []string
	for _, statement := range recorder.statements {
		upper := strings.ToUpper(strings.TrimSpace(statement))
		if strings.HasPrefix(upper, "ALTER") || strings.HasPrefix(upper, "CREATE") || strings.HasPrefix(upper, "DROP") {
			ddl = append(ddl, statement)
		}
	}
	require.Empty(t, ddl, "restart with an unchanged schema must not issue DDL")
}

// 归一化只跳过等值默认值；默认值真的变了仍要迁移。
func TestMySQLMigrationDialectorKeepsRealDecimalDefaultChanges(t *testing.T) {
	plain := testdb.OpenMySQL8(t, &GroupMonitoringStat{})
	sqlDB, err := plain.DB()
	require.NoError(t, err)
	db, err := gorm.Open(mysqlMigrationDialector{mysql.Dialector{Config: &mysql.Config{Conn: sqlDB}}}, &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.Exec("ALTER TABLE group_monitoring_stats MODIFY COLUMN group_ratio decimal(10,4) DEFAULT 2").Error)

	recorder := &ddlRecorder{Interface: logger.Discard}
	require.NoError(t, db.Session(&gorm.Session{Logger: recorder}).AutoMigrate(&GroupMonitoringStat{}))
	var altered bool
	for _, statement := range recorder.statements {
		if strings.Contains(statement, "MODIFY COLUMN `group_ratio`") {
			altered = true
		}
	}
	require.True(t, altered, "a changed decimal default must still be migrated")

	var columnDefault string
	require.NoError(t, db.Raw(`SELECT COLUMN_DEFAULT FROM information_schema.columns
		WHERE table_schema = DATABASE() AND table_name = 'group_monitoring_stats' AND column_name = 'group_ratio'`).Scan(&columnDefault).Error)
	require.Equal(t, "1.0000", columnDefault)
}
