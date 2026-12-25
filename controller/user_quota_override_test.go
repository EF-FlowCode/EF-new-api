package controller

import (
	"fmt"
	"net/http"
	"testing"

	"eflow.local/new-api/common"
	"eflow.local/new-api/constant"
	"eflow.local/new-api/model"
	"github.com/alicebob/miniredis/v2"
	"github.com/go-redis/redis/v8"
	"github.com/stretchr/testify/require"
)

func TestManageUserQuotaOverrideRefreshesNextReservation(t *testing.T) {
	db := useStepUpTestDB(t)
	root := model.User{Username: "quota-root", Password: "hash", AffCode: "qrt", Role: common.RoleRootUser}
	target := model.User{Username: "quota-target", Password: "hash", AffCode: "qtg", Role: common.RoleCommonUser}
	require.NoError(t, db.Create(&root).Error)
	require.NoError(t, db.Create(&target).Error)
	h := newStepUpHarness(t, &root)
	h.engine.POST("/manage", func(c *ginContext) { asStepUpUser(t, c); ManageUser(c) })
	server := miniredis.RunT(t)
	oldRDB, oldBatch := common.RDB, common.BatchUpdateEnabled
	common.RDB, common.RedisEnabled = redis.NewClient(&redis.Options{Addr: server.Addr()}), true
	common.BatchUpdateEnabled = false
	t.Cleanup(func() {
		_ = common.RDB.Close()
		common.RDB, common.BatchUpdateEnabled = oldRDB, oldBatch
	})
	cached, err := model.GetUserCache(target.Id)
	require.NoError(t, err)
	require.Zero(t, cached.Quota)
	_, result := h.do(http.MethodPost, "/manage", fmt.Sprintf(`{"id":%d,"action":"add_quota","mode":"override","value":100}`, target.Id), "")
	require.Equal(t, true, result["success"], result)
	reserved, err := model.TryReserveUserQuota(target.Id, 25)
	require.NoError(t, err)
	require.True(t, reserved)
	require.NoError(t, db.First(&target, target.Id).Error)
	require.Equal(t, 75, target.Quota)
	cached, err = model.GetUserCache(target.Id)
	require.NoError(t, err)
	require.Equal(t, 75, cached.Quota)
}

func TestManageUserQuotaOverrideCacheFailureAuditsTheCommittedWrite(t *testing.T) {
	db := useStepUpTestDB(t)
	root := model.User{Username: "quota-root-c", Password: "hash", AffCode: "qrc", Role: common.RoleRootUser}
	target := model.User{Username: "quota-target-c", Password: "hash", AffCode: "qtc", Role: common.RoleCommonUser}
	require.NoError(t, db.Create(&root).Error)
	require.NoError(t, db.Create(&target).Error)
	h := newStepUpHarness(t, &root)
	auditMarked := false
	h.engine.POST("/manage", func(c *ginContext) {
		asStepUpUser(t, c)
		ManageUser(c)
		auditMarked = common.GetContextKeyBool(c, constant.ContextKeyAuditLogged)
	})
	server := miniredis.RunT(t)
	oldRDB, oldBatch := common.RDB, common.BatchUpdateEnabled
	common.RDB, common.RedisEnabled = redis.NewClient(&redis.Options{Addr: server.Addr()}), true
	common.BatchUpdateEnabled = false
	t.Cleanup(func() {
		_ = common.RDB.Close()
		common.RDB, common.BatchUpdateEnabled = oldRDB, oldBatch
	})
	server.Close()

	_, result := h.do(http.MethodPost, "/manage", fmt.Sprintf(`{"id":%d,"action":"add_quota","mode":"override","value":100}`, target.Id), "")
	require.Equal(t, false, result["success"], result)
	require.Equal(t, "The quota was saved, but the balance cache could not be cleared: {{error}}", result["message_key"], result)
	require.NoError(t, db.First(&target, target.Id).Error)
	require.Equal(t, 100, target.Quota)

	var wallet int64
	require.NoError(t, model.LOG_DB.Model(&model.Log{}).Where("user_id = ? AND type = ?", target.Id, model.LogTypeManage).Count(&wallet).Error)
	require.EqualValues(t, 1, wallet)
	var audits []model.AuditLog
	require.NoError(t, model.LOG_DB.Table("audit_logs").Where("action = ?", "user.manage").Find(&audits).Error)
	require.Len(t, audits, 1)
	require.True(t, audits[0].Success, "the committed override must not be audited as failed")
	require.NotNil(t, audits[0].Other.Op)
	require.JSONEq(t, `false`, rawAuditParam(t, audits[0].Other.Op.Params["cache_invalidated"]))
	require.JSONEq(t, fmt.Sprintf(`%d`, target.Id), rawAuditParam(t, audits[0].Other.Op.Params["target_user_id"]))
	require.True(t, auditMarked, "the route fallback audit must not record a second, failed event")
}
