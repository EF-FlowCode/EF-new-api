package controller

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"eflow.local/new-api/internal/testdb"
	"eflow.local/new-api/model"
	"github.com/stretchr/testify/require"
)

// referenceUserLogsExportZip 是对照：一次取回全部行（旧读取方式，全字段），整批交给导出写入器，
// 充值明细用同一个读取函数。用来核对分批读取、边读边写的结果与之逐字节相同。
func referenceUserLogsExportZip(t *testing.T, filter model.UserLogExportFilter, opts model.UserLogExportOptions, logs []*model.Log, truncated bool) []byte {
	t.Helper()
	w, err := newUserLogsExportWriter(filter)
	require.NoError(t, err)
	require.NoError(t, w.writeLogs(logs))
	recharges, rechargeTruncated, err := model.ListRechargeExportRows(filter, opts)
	require.NoError(t, err)
	zipBytes, err := w.finish(truncated, recharges, rechargeTruncated)
	require.NoError(t, err)
	return zipBytes
}

// legacyFetchUserLogsForExport 按旧读取方式取数：一条语句按 created_at、id 升序取 rowLimit+1 行全字段，
// 超出则截断，再从返还凭证表补已返还额度（只认消费类型且凭证归属同一用户）。
// 只支持这里用到的筛选项；模型名等筛选与旧查询的逐行对照在 model 包的测试里。
func legacyFetchUserLogsForExport(t *testing.T, f model.UserLogExportFilter, rowLimit int) (logs []*model.Log, truncated bool) {
	t.Helper()
	require.Empty(t, f.ModelName+f.TokenName+f.Group+f.RequestId+f.UpstreamRequestId, "filter not supported by the legacy reference")

	tx := model.LOG_DB.Where("logs.user_id = ?", f.UserId)
	if f.LogType != model.LogTypeUnknown {
		tx = tx.Where("logs.type = ?", f.LogType)
	}
	if f.StartTimestamp != 0 {
		tx = tx.Where("logs.created_at >= ?", f.StartTimestamp)
	}
	if f.EndTimestamp != 0 {
		tx = tx.Where("logs.created_at <= ?", f.EndTimestamp)
	}
	require.NoError(t, tx.Order("logs.created_at asc, logs.id asc").Limit(rowLimit+1).Find(&logs).Error)
	if len(logs) > rowLimit {
		logs = logs[:rowLimit]
		truncated = true
	}

	for start := 0; start < len(logs); start += 1000 {
		chunk := logs[start:min(start+1000, len(logs))]
		ids := make([]int, 0, len(chunk))
		for _, log := range chunk {
			if log.Type == model.LogTypeConsume {
				ids = append(ids, log.Id)
			}
		}
		if len(ids) == 0 {
			continue
		}
		var receipts []model.UsageRefundReceipt
		require.NoError(t, model.DB.Where("source_log_id IN ?", ids).Find(&receipts).Error)
		byID := make(map[int]model.UsageRefundReceipt, len(receipts))
		for _, receipt := range receipts {
			byID[receipt.SourceLogID] = receipt
		}
		for _, log := range chunk {
			if receipt, ok := byID[log.Id]; ok && receipt.UserID == log.UserId && log.Type == model.LogTypeConsume {
				log.UsageRefund = &model.UsageRefundLogMark{BatchID: receipt.BatchID, Quota: receipt.Quota, RefundedAt: receipt.CreatedAt}
			}
		}
	}
	return logs, truncated
}

// requireSameExportZip 核对两个 ZIP 的条目名、条目顺序和每个文件的内容逐字节相同，
// 最后连整个 ZIP 的字节也要相同。
func requireSameExportZip(t *testing.T, want []byte, got []byte, msg string) {
	t.Helper()
	wantEntries := readExportZipEntries(t, want)
	gotEntries := readExportZipEntries(t, got)
	require.Len(t, gotEntries, len(wantEntries), msg)
	for i := range wantEntries {
		require.Equal(t, wantEntries[i].name, gotEntries[i].name, msg)
		require.Equal(t, len(wantEntries[i].data), len(gotEntries[i].data), "%s: size of %s", msg, wantEntries[i].name)
		require.True(t, bytes.Equal(wantEntries[i].data, gotEntries[i].data), "%s: content of %s differs", msg, wantEntries[i].name)
	}
	require.True(t, bytes.Equal(want, got), "%s: zip bytes differ", msg)
}

func TestUserLogsExportMatchesSingleQueryOutputMySQL(t *testing.T) {
	useLogExportFixture(t, 3000)

	all := model.UserLogExportFilter{UserId: logExportFixtureUser}
	allLogs, _ := legacyFetchUserLogsForExport(t, all, 100000)
	rows := len(allLogs)
	require.Greater(t, rows, 2500)

	filters := map[string]model.UserLogExportFilter{
		"all types":   all,
		"consume":     {UserId: logExportFixtureUser, LogType: model.LogTypeConsume},
		"refund type": {UserId: logExportFixtureUser, LogType: model.LogTypeRefund},
		"time range":  {UserId: logExportFixtureUser, StartTimestamp: logExportFixtureBase + 500, EndTimestamp: logExportFixtureBase + 9000},
		"hot second":  {UserId: logExportFixtureUser, StartTimestamp: logExportFixtureBase + logExportFixtureHotSecond, EndTimestamp: logExportFixtureBase + logExportFixtureHotSecond},
		"other user":  {UserId: logExportFixtureOther},
		"no rows":     {UserId: 9999},
	}
	options := map[string]model.UserLogExportOptions{
		"sync defaults":           model.SyncUserLogExportOptions(),
		"offline defaults":        offlineUserLogExportOptions(),
		"batch 1000":              {RowLimit: 100000, QueryTimeout: time.Minute, BatchSize: 1000},
		"batch 999":               {RowLimit: 100000, QueryTimeout: time.Minute, BatchSize: 999},
		"batch 64":                {RowLimit: 100000, QueryTimeout: time.Minute, BatchSize: 64},
		"batch equal to rows":     {RowLimit: 100000, QueryTimeout: time.Minute, BatchSize: rows},
		"batch one under rows":    {RowLimit: 100000, QueryTimeout: time.Minute, BatchSize: rows - 1},
		"batch one over rows":     {RowLimit: 100000, QueryTimeout: time.Minute, BatchSize: rows + 1},
		"limit equal to rows":     {RowLimit: rows, QueryTimeout: time.Minute, BatchSize: 500},
		"limit one under rows":    {RowLimit: rows - 1, QueryTimeout: time.Minute, BatchSize: 500},
		"limit on batch boundary": {RowLimit: 1000, QueryTimeout: time.Minute, BatchSize: 500},
		"limit inside a batch":    {RowLimit: 777, QueryTimeout: time.Minute, BatchSize: 500},
		"limit under one batch":   {RowLimit: 10, QueryTimeout: time.Minute, BatchSize: 500},
	}

	truncatedCases := 0
	for filterName, filter := range filters {
		for optionName, opts := range options {
			msg := fmt.Sprintf("filter %q, options %q", filterName, optionName)
			logs, truncated := legacyFetchUserLogsForExport(t, filter, opts.RowLimit)
			want := referenceUserLogsExportZip(t, filter, opts, logs, truncated)

			got, err := buildUserLogsExport(filter, opts)
			require.NoError(t, err, msg)
			require.Equal(t, len(logs), got.rows, msg)
			require.Equal(t, truncated, got.truncated, msg)
			requireSameExportZip(t, want, got.zip, msg)
			if truncated {
				truncatedCases++
			}
		}
	}
	require.GreaterOrEqual(t, truncatedCases, 8, "the row limit must be exercised")
}

// 同步下载与离线邮件导出格式一致：没有触达行数上限时两者产物逐字节相同。
func TestSyncAndOfflineExportsAreIdenticalMySQL(t *testing.T) {
	useLogExportFixture(t, 2000)
	filter := model.UserLogExportFilter{UserId: logExportFixtureUser}
	syncExport, err := buildUserLogsExport(filter, model.SyncUserLogExportOptions())
	require.NoError(t, err)
	offlineExport, err := buildUserLogsExport(filter, offlineUserLogExportOptions())
	require.NoError(t, err)
	require.False(t, syncExport.truncated)
	requireSameExportZip(t, syncExport.zip, offlineExport.zip, "sync vs offline")
	s := readExportSheets(t, syncExport.zip)
	require.Greater(t, len(s.recharge), 1, "fixture top-ups appear in the recharge sheet")
}

func TestUserLogsExportWithoutRowsMySQL(t *testing.T) {
	useLogExportFixture(t, 50)

	got, err := buildUserLogsExport(model.UserLogExportFilter{UserId: 9999}, model.SyncUserLogExportOptions())
	require.NoError(t, err)
	require.Zero(t, got.rows)
	require.False(t, got.truncated)

	entries := readExportZipEntries(t, got.zip)
	require.Len(t, entries, 4)
	require.Equal(t, "使用明细.csv", entries[0].name)
	require.Equal(t, "\xEF\xBB\xBF时间,类型,"+strings.Join(detailHeader, ",")+"\n", string(entries[0].data))
	require.Equal(t, "充值明细.csv", entries[1].name)
	require.Equal(t, "\xEF\xBB\xBF时间,类型,金额(元),额度,实付金额,支付方式,订单号或兑换码,是否计入余额,说明\n", string(entries[1].data))
	require.Equal(t, "对账汇总.csv", entries[2].name)
	require.Contains(t, string(entries[2].data), "\n总计,0,0,0,0,0,0.000000,0.000000,0.000000,0,0\n")
	require.Contains(t, string(entries[2].data), "期间净变化,0.000000,0,")
	require.Equal(t, "价格说明.csv", entries[3].name)
}

// 查询失败时同步导出仍然返回 JSON 错误，没有写出任何 ZIP 内容或下载响应头；
// 查询失败不算打包失败。
func TestSyncLogExportReturnsJSONWhenQueryFailsMySQL(t *testing.T) {
	// 这个库里没有 logs 表。
	db := testdb.OpenMySQL8(t)
	oldDB, oldLogDB := model.DB, model.LOG_DB
	model.DB, model.LOG_DB = db, db
	t.Cleanup(func() { model.DB, model.LOG_DB = oldDB, oldLogDB })

	filter := model.UserLogExportFilter{UserId: logExportFixtureUser}
	w := runSyncLogExport(t, filter)
	require.Contains(t, w.Header().Get("Content-Type"), "application/json")
	require.Empty(t, w.Header().Get("Content-Disposition"))
	require.JSONEq(t, `{"success":false,"message":"Failed to export logs","message_key":"Failed to export logs"}`, w.Body.String())

	_, err := buildUserLogsExport(filter, offlineUserLogExportOptions())
	require.EqualError(t, err, "Failed to export logs")
	var packErr *userLogsExportPackError
	require.False(t, errors.As(err, &packErr))
}

func TestUserLogsExportPackErrorKeepsUnderlyingMessage(t *testing.T) {
	inner := errors.New("zip: write failed")
	var err error = &userLogsExportPackError{inner}
	require.EqualError(t, err, "zip: write failed")
	require.ErrorIs(t, err, inner)
	var packErr *userLogsExportPackError
	require.True(t, errors.As(err, &packErr))
}

func TestOfflineUserLogExportOptions(t *testing.T) {
	require.Equal(t, model.UserLogExportOptions{RowLimit: 300000, QueryTimeout: 120 * time.Second}, offlineUserLogExportOptions())
}
