package model

import (
	"testing"

	"eflow.local/new-api/common"
	"eflow.local/new-api/logger"
	"github.com/alicebob/miniredis/v2"
	"github.com/go-redis/redis/v8"
	"github.com/stretchr/testify/require"
)

// The override mode replaces the unfrozen balance through SetUserQuota: the
// logged snapshot is the value that was overwritten and the next reservation
// sees the new balance instead of a stale cached one.
func TestRefundOverrideSnapshotsUnderLockAndInvalidatesCache(t *testing.T) {
	db := useModelIntegrationTestDB(t, &User{}, &Ticket{}, &TicketRefund{}, &TicketMessage{}, &Log{})
	server := miniredis.RunT(t)
	oldRDB := common.RDB
	common.RDB, common.RedisEnabled = redis.NewClient(&redis.Options{Addr: server.Addr()}), true
	t.Cleanup(func() { _ = common.RDB.Close(); common.RDB = oldRDB })

	user := User{Username: "refund-override", Password: "x", Quota: 1000, Group: "default"}
	require.NoError(t, db.Create(&user).Error)
	_, refund, _, err := CreateRefundTicket(CreateRefundTicketParams{
		UserId: user.Id, Username: user.Username, RefundQuota: 400,
		PayeeType: RefundPayeeTypeAlipay, PayeeName: "n", PayeeAccount: "a", Contact: "c",
	})
	require.NoError(t, err)
	cached, err := GetUserCache(user.Id)
	require.NoError(t, err)
	require.Equal(t, 600, cached.Quota, "the frozen amount is already deducted and cached")

	_, _, _, err = UpdateRefundStatus(UpdateRefundStatusParams{
		TicketId: refund.TicketId, AdminId: 1, RefundStatus: RefundStatusRefunded,
		QuotaMode: RefundQuotaModeOverride, ActualRefundQuota: 50,
	})
	require.NoError(t, err)

	reserved, err := TryReserveUserQuota(user.Id, 50)
	require.NoError(t, err)
	require.True(t, reserved)
	reserved, err = TryReserveUserQuota(user.Id, 1)
	require.NoError(t, err)
	require.False(t, reserved, "a stale cached balance must not allow spending past the override")
	var reloaded User
	require.NoError(t, db.First(&reloaded, user.Id).Error)
	require.Equal(t, 0, reloaded.Quota)

	var log Log
	require.NoError(t, db.Where("user_id = ? AND type = ?", user.Id, LogTypeManage).Last(&log).Error)
	// Unfrozen balance 600+400 is the overwritten snapshot; 50 is the target.
	require.Contains(t, log.Content, logger.LogQuota(1000)+" → 覆盖为 "+logger.LogQuota(50))
}
