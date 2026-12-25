package model

import (
	"testing"
	"time"

	"eflow.local/new-api/internal/testdb"
	"github.com/stretchr/testify/require"
)

// eflow: 两步验证表新增 last_used_step（已消费的最大 TOTP 时间步）。蓝绿发布不能在迁移里改表结构，
// 发布前需在线预建（INSTANT）。本用例锁定手动 DDL 与模型定义一致，并确认旧版本进程在新表上照常读写。
func TestTwoFALastUsedStepManualDDL(t *testing.T) {
	db := testdb.OpenMySQL8(t, &TwoFA{})
	showCreate := func() string {
		var name, ddl string
		require.NoError(t, db.Raw("SHOW CREATE TABLE two_fas").Row().Scan(&name, &ddl))
		return ddl
	}
	// 模拟线上旧表及存量行。
	require.NoError(t, db.Exec("ALTER TABLE two_fas DROP COLUMN last_used_step").Error)
	require.NoError(t, db.Exec("INSERT INTO two_fas (user_id, secret, is_enabled) VALUES (1, 's', true)").Error)
	// 发布前执行的线上 DDL。
	require.NoError(t, db.Exec("ALTER TABLE two_fas ADD COLUMN last_used_step BIGINT NOT NULL DEFAULT 0, ALGORITHM=INSTANT").Error)
	before := showCreate()
	require.NoError(t, db.AutoMigrate(&TwoFA{}))
	require.Equal(t, before, showCreate(), "AutoMigrate changed two_fas after the manual DDL")

	// 旧版本不认识新列：插入取默认值，整行保存不影响已消费的时间步。
	require.NoError(t, db.Exec("INSERT INTO two_fas (user_id, secret, is_enabled) VALUES (2, 's', false)").Error)
	var steps []int64
	require.NoError(t, db.Table("two_fas").Order("user_id").Pluck("last_used_step", &steps).Error)
	require.Equal(t, []int64{0, 0}, steps)
	require.NoError(t, db.Exec("UPDATE two_fas SET last_used_step = 42 WHERE user_id = 1").Error)
	require.NoError(t, db.Omit("LastUsedStep").Save(&TwoFA{Id: 1, UserId: 1, Secret: "s", IsEnabled: true, CreatedAt: time.Now()}).Error)
	require.NoError(t, db.Table("two_fas").Where("user_id = 1").Pluck("last_used_step", &steps).Error)
	require.Equal(t, []int64{42}, steps)
}
