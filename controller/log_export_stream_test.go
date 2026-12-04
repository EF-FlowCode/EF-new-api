package controller

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"strconv"
	"testing"
	"time"

	"eflow.local/new-api/internal/testdb"
	"eflow.local/new-api/model"
	"github.com/stretchr/testify/require"
)

// 以下 legacy* 是导出改成分批读取、边读边写之前的实现，留在测试里当对照：
// 一次取回全部行（全字段），先把所有行拼成 [][]string 再写 CSV。

// legacyWriteCSVWithBOM 原样保留的旧写法。
func legacyWriteCSVWithBOM(zw *zip.Writer, name string, rows [][]string) error {
	w, err := zw.CreateHeader(&zip.FileHeader{
		Name:   name,
		Method: zip.Deflate,
		Flags:  0x800,
	})
	if err != nil {
		return err
	}
	if _, err = w.Write([]byte{0xEF, 0xBB, 0xBF}); err != nil {
		return err
	}
	cw := csv.NewWriter(w)
	if err = cw.WriteAll(rows); err != nil {
		return err
	}
	cw.Flush()
	return cw.Error()
}

// legacyBuildUserLogsExportZip 原样保留的旧拼表逻辑。
func legacyBuildUserLogsExportZip(logs []*model.Log, truncated bool) ([]byte, error) {
	detail := [][]string{{
		"时间", "类型", "模型", "分组", "Token名称",
		"输入Tokens", "输出Tokens", "用时(秒)", "是否流式", "消费金额(元)", "已返还额度(元)", "RequestID",
	}}

	type agg struct {
		count, prompt, completion, quota, refunded int
	}
	summary := make(map[string]*agg)
	var order []string
	var totalCount, totalPrompt, totalCompletion, totalQuota, totalRefunded int

	for _, l := range logs {
		stream := "否"
		if l.IsStream {
			stream = "是"
		}
		refunded := 0
		if l.UsageRefund != nil {
			refunded = l.UsageRefund.Quota
		}
		detail = append(detail, []string{
			time.Unix(l.CreatedAt, 0).Format("2006-01-02 15:04:05"),
			logTypeLabelZh[l.Type],
			csvSafeText(l.ModelName),
			csvSafeText(l.Group),
			csvSafeText(l.TokenName),
			strconv.Itoa(l.PromptTokens),
			strconv.Itoa(l.CompletionTokens),
			strconv.Itoa(l.UseTime),
			stream,
			quotaToYuan(l.Quota),
			quotaToYuan(refunded),
			csvSafeText(l.RequestId),
		})

		key := l.ModelName
		if key == "" {
			key = "(无模型)"
		}
		a := summary[key]
		if a == nil {
			a = &agg{}
			summary[key] = a
			order = append(order, key)
		}
		a.count++
		a.prompt += l.PromptTokens
		a.completion += l.CompletionTokens
		a.quota += l.Quota
		a.refunded += refunded

		totalCount++
		totalPrompt += l.PromptTokens
		totalCompletion += l.CompletionTokens
		totalQuota += l.Quota
		totalRefunded += refunded
	}

	summaryRows := [][]string{{
		"模型", "调用次数", "输入Tokens合计", "输出Tokens合计", "消费金额(元)合计", "已返还(元)合计", "净消费(元)合计",
	}}
	for _, k := range order {
		a := summary[k]
		summaryRows = append(summaryRows, []string{
			csvSafeText(k),
			strconv.Itoa(a.count),
			strconv.Itoa(a.prompt),
			strconv.Itoa(a.completion),
			quotaToYuan(a.quota),
			quotaToYuan(a.refunded),
			quotaToYuan(a.quota - a.refunded),
		})
	}
	summaryRows = append(summaryRows, []string{
		"总计",
		strconv.Itoa(totalCount),
		strconv.Itoa(totalPrompt),
		strconv.Itoa(totalCompletion),
		quotaToYuan(totalQuota),
		quotaToYuan(totalRefunded),
		quotaToYuan(totalQuota - totalRefunded),
	})
	if truncated {
		summaryRows = append(summaryRows, []string{
			fmt.Sprintf("注：导出已达单次上限 %d 条，仅含时间最早的部分，请缩小时间范围分批导出", len(logs)),
			"", "", "", "", "", "",
		})
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	if err := legacyWriteCSVWithBOM(zw, "使用明细.csv", detail); err != nil {
		return nil, err
	}
	if err := legacyWriteCSVWithBOM(zw, "消费汇总.csv", summaryRows); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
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

func TestUserLogsExportMatchesLegacyOutputMySQL(t *testing.T) {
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
			want, err := legacyBuildUserLogsExportZip(logs, truncated)
			require.NoError(t, err, msg)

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

func TestUserLogsExportWithoutRowsMySQL(t *testing.T) {
	useLogExportFixture(t, 50)

	got, err := buildUserLogsExport(model.UserLogExportFilter{UserId: 9999}, model.SyncUserLogExportOptions())
	require.NoError(t, err)
	require.Zero(t, got.rows)
	require.False(t, got.truncated)

	entries := readExportZipEntries(t, got.zip)
	require.Len(t, entries, 2)
	require.Equal(t, "使用明细.csv", entries[0].name)
	require.Equal(t,
		"\xEF\xBB\xBF时间,类型,模型,分组,Token名称,输入Tokens,输出Tokens,用时(秒),是否流式,消费金额(元),已返还额度(元),RequestID\n",
		string(entries[0].data))
	require.Equal(t, "消费汇总.csv", entries[1].name)
	require.Equal(t,
		"\xEF\xBB\xBF模型,调用次数,输入Tokens合计,输出Tokens合计,消费金额(元)合计,已返还(元)合计,净消费(元)合计\n"+
			"总计,0,0,0,0.000000,0.000000,0.000000\n",
		string(entries[1].data))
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
	require.JSONEq(t, `{"success":false,"message":"导出日志失败"}`, w.Body.String())

	_, err := buildUserLogsExport(filter, offlineUserLogExportOptions())
	require.EqualError(t, err, "导出日志失败")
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
