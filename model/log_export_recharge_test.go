package model

import (
	"strconv"
	"testing"
	"time"

	"eflow.local/new-api/common"
	"eflow.local/new-api/logger"

	"github.com/stretchr/testify/require"
)

// eflow: 导出「充值明细」：支付订单、兑换码、管理员加减额度、签到、赠送、退款工单，按时间筛选，
// 只列本人的记录；在线支付日志与 top_ups 重复不列，与额度无关的管理日志不列。
func TestListRechargeExportRows(t *testing.T) {
	db := useModelIntegrationTestDB(t, &Log{}, &TopUp{}, &Redemption{}, &User{})
	oldUnit := common.GetQuotaPerUnit()
	require.NoError(t, common.SetQuotaPerUnit(500000))
	t.Cleanup(func() { require.NoError(t, common.SetQuotaPerUnit(oldUnit)) })

	const me, other = 801, 802
	const from, to = int64(1000), int64(5000)
	unit := 500000

	require.NoError(t, db.Create(&[]TopUp{
		{UserId: me, Amount: 10, Money: 70, TradeNo: "T-ok", PaymentMethod: "alipay", CreateTime: 1100, CompleteTime: 1200, Status: common.TopUpStatusSuccess},
		{UserId: me, Amount: 5, Money: 35, TradeNo: "T-pending", PaymentMethod: "alipay", CreateTime: 1300, Status: common.TopUpStatusPending},
		{UserId: me, Amount: 8, Money: 56, TradeNo: "T-late", PaymentMethod: "wxpay", CreateTime: 6000, CompleteTime: 6001, Status: common.TopUpStatusSuccess},
		{UserId: other, Amount: 9, Money: 63, TradeNo: "T-other", PaymentMethod: "alipay", CreateTime: 1400, CompleteTime: 1400, Status: common.TopUpStatusSuccess},
	}).Error)
	code := Redemption{Key: "ABCDEFGHIJKLMNOPQRSTUVWXYZ012345", Name: "gift", Quota: 3 * unit, UsedUserId: me, RedeemedTime: 1500, Status: 3}
	require.NoError(t, db.Create(&code).Error)

	logs := []Log{
		{UserId: me, CreatedAt: 1500, Type: LogTypeTopup, Content: "通过兑换码充值 " + logger.LogQuota(3*unit) + "，兑换码ID " + itoa(code.Id)},
		{UserId: me, CreatedAt: 1201, Type: LogTypeTopup, Content: "使用在线充值成功，充值金额: " + logger.LogQuota(10*unit) + "，支付金额：70.000000"},
		{UserId: me, CreatedAt: 1600, Type: LogTypeManage, Content: "管理员增加用户额度 " + logger.LogQuota(2*unit)},
		{UserId: me, CreatedAt: 1700, Type: LogTypeManage, Content: "管理员减少用户额度 " + logger.LogQuota(unit/2)},
		{UserId: me, CreatedAt: 1800, Type: LogTypeManage, Content: "管理员覆盖用户额度从 " + logger.LogQuota(unit) + " 为 " + logger.LogQuota(4*unit)},
		{UserId: me, CreatedAt: 1900, Type: LogTypeManage, Content: "admin cleared github binding for user me"},
		{UserId: me, CreatedAt: 2000, Type: LogTypeSystem, Content: "用户签到，获得额度 " + logger.LogQuota(unit/10)},
		{UserId: me, CreatedAt: 2100, Type: LogTypeSystem, Content: "使用邀请码赠送 " + logger.LogQuota(unit)},
		{UserId: me, CreatedAt: 2200, Type: LogTypeSystem, Content: "邀请用户赠送 " + logger.LogQuota(unit)},
		{UserId: me, CreatedAt: 2250, Type: LogTypeSystem, Content: "邀请额度划转到余额 " + logger.LogQuota(2*unit)},
		{UserId: me, CreatedAt: 2300, Type: LogTypeSystem, Content: "提交退款申请，扣减余额 " + logger.LogQuota(unit) + "（工单 #12，冻结待审核）"},
		{UserId: me, CreatedAt: 2400, Type: LogTypeManage, Content: "管理员驳回退款，退还额度 " + logger.LogQuota(unit) + "（工单 #12）"},
		{UserId: me, CreatedAt: 2500, Type: LogTypeSystem, Content: "成功启用两步验证"},
		{UserId: me, CreatedAt: 2600, Type: LogTypeConsume, Content: "consume", Quota: 999},
		{UserId: me, CreatedAt: 7000, Type: LogTypeManage, Content: "管理员增加用户额度 " + logger.LogQuota(unit)},
		{UserId: other, CreatedAt: 1600, Type: LogTypeManage, Content: "管理员增加用户额度 " + logger.LogQuota(unit)},
	}
	require.NoError(t, db.Create(&logs).Error)

	opts := UserLogExportOptions{QueryTimeout: time.Minute}
	rows, truncated, err := ListRechargeExportRows(UserLogExportFilter{UserId: me, StartTimestamp: from, EndTimestamp: to}, opts)
	require.NoError(t, err)
	require.False(t, truncated)

	type brief struct {
		kind  string
		quota int
		ref   string
		into  bool
	}
	got := make([]brief, 0, len(rows))
	for _, r := range rows {
		require.True(t, r.QuotaKnown, r.Kind)
		require.Equal(t, me, r.UserId)
		got = append(got, brief{r.Kind, r.Quota, r.Reference, r.IntoBalance})
	}
	require.Equal(t, []brief{
		{RechargeKindPayment, 10 * unit, "T-ok", true},
		{RechargeKindRedemption, 3 * unit, "****2345", true},
		{RechargeKindAdminAdd, 2 * unit, "", true},
		{RechargeKindAdminSub, -unit / 2, "", true},
		{RechargeKindAdminSet, 3 * unit, "", true},
		{RechargeKindCheckin, unit / 10, "", true},
		{RechargeKindInvitee, unit, "", true},
		{RechargeKindInviter, unit, "", false},
		{RechargeKindAffTransfer, 2 * unit, "", true},
		{RechargeKindRefundApply, -unit, "工单 #12", true},
		{RechargeKindRefundReturn, unit, "工单 #12", true},
	}, got)
	require.InDelta(t, 10, rows[0].Amount, 1e-9)
	require.InDelta(t, 70, rows[0].PaidMoney, 1e-9)
	require.Equal(t, "alipay", rows[0].PaymentMethod)
	require.InDelta(t, 3, rows[1].Amount, 1e-9)

	// 不限用户（超级管理员）：按天分段读日志，带上支付订单的用户名。
	require.NoError(t, db.Create(&User{Id: other, Username: "someone", Password: "x", AffCode: "rch1"}).Error)
	all, _, err := ListRechargeExportRows(UserLogExportFilter{Admin: true, StartTimestamp: from, EndTimestamp: to}, opts)
	require.NoError(t, err)
	require.Len(t, all, len(rows)+2)
	for _, r := range all {
		if r.Reference == "T-other" {
			require.Equal(t, "someone", r.Username)
		}
	}

	// 用户自助导出必须带用户。
	_, _, err = ListRechargeExportRows(UserLogExportFilter{}, opts)
	require.Error(t, err)
}

// eflow: 邀请额度划转到余额成功后写一条系统日志，充值明细据此列出并计入余额。
func TestTransferAffQuotaRecordsLog(t *testing.T) {
	db := useModelIntegrationTestDB(t, &User{}, &Log{})
	oldUnit := common.GetQuotaPerUnit()
	require.NoError(t, common.SetQuotaPerUnit(500000))
	t.Cleanup(func() { require.NoError(t, common.SetQuotaPerUnit(oldUnit)) })
	u := User{Username: "aff-user", Password: "x", AffCode: "aff1", AffQuota: 2_000_000, Status: common.UserStatusEnabled}
	require.NoError(t, db.Create(&u).Error)

	require.NoError(t, u.TransferAffQuotaToQuota(1_000_000))
	var logs []Log
	require.NoError(t, db.Where("user_id = ? AND type = ?", u.Id, LogTypeSystem).Find(&logs).Error)
	require.Len(t, logs, 1)
	row, _, ok := classifyRechargeLog(&logs[0])
	require.True(t, ok)
	require.Equal(t, RechargeKindAffTransfer, row.Kind)
	require.Equal(t, 1_000_000, row.Quota)
	require.True(t, row.IntoBalance)

	// 失败的划转不写日志。
	require.Error(t, u.TransferAffQuotaToQuota(5_000_000))
	var count int64
	require.NoError(t, db.Model(&Log{}).Where("user_id = ?", u.Id).Count(&count).Error)
	require.EqualValues(t, 1, count)
}

func TestParseLogQuotasAndMaskKey(t *testing.T) {
	oldUnit := common.GetQuotaPerUnit()
	require.NoError(t, common.SetQuotaPerUnit(500000))
	t.Cleanup(func() { require.NoError(t, common.SetQuotaPerUnit(oldUnit)) })
	require.Equal(t, []int{500000, 2000000}, parseLogQuotas("从 ＄1.000000 额度 为 ＄4.000000 额度"))
	require.Equal(t, []int{1234}, parseLogQuotas("赠送 1234 点额度"))
	require.Empty(t, parseLogQuotas("成功启用两步验证"))
	require.Equal(t, "****wxyz", maskRedemptionKey("abcdefwxyz"))
	require.Equal(t, "****", maskRedemptionKey("abc"))
}

func itoa(v int) string { return strconv.Itoa(v) }
