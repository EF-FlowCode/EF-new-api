package model

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"eflow.local/new-api/common"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// collectUserLogsForExport 把分批导出的各批拼回一个切片，只给测试用。
func collectUserLogsForExport(f UserLogExportFilter, opts UserLogExportOptions) (logs []*Log, truncated bool, err error) {
	truncated, err = ForEachUserLogExportBatch(f, opts, func(batch []*Log) error {
		logs = append(logs, batch...)
		return nil
	})
	if err != nil {
		return nil, false, err
	}
	return logs, truncated, nil
}

// legacyGetUserLogsForExportWithLimit 是改成分批读取之前的实现（一次 Find 取回全部行、全字段），
// 原样保留在测试里当对照，用来核对分批读取拿到的行与顺序完全相同。
func legacyGetUserLogsForExportWithLimit(f UserLogExportFilter, rowLimit int, queryTimeout time.Duration) (logs []*Log, truncated bool, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), queryTimeout)
	defer cancel()
	logDB := LOG_DB.WithContext(ctx)

	var tx *gorm.DB
	if f.LogType == LogTypeUnknown {
		tx = logDB.Where("logs.user_id = ?", f.UserId)
	} else {
		tx = logDB.Where("logs.user_id = ? and logs.type = ?", f.UserId, f.LogType)
	}

	tx = applyLogModelFilter(tx, "logs.model_name", f.ModelName)
	tx = applyLogTokenFilter(tx, "logs.token_name", f.TokenName)
	if f.RequestId != "" {
		tx = tx.Where("logs.request_id = ?", f.RequestId)
	}
	if f.UpstreamRequestId != "" {
		tx = tx.Where("logs.upstream_request_id = ?", f.UpstreamRequestId)
	}
	if f.StartTimestamp != 0 {
		tx = tx.Where("logs.created_at >= ?", f.StartTimestamp)
	}
	if f.EndTimestamp != 0 {
		tx = tx.Where("logs.created_at <= ?", f.EndTimestamp)
	}
	if f.Group != "" {
		tx = tx.Where("logs."+logGroupCol+" = ?", f.Group)
	}

	err = tx.Order("logs.created_at asc, logs.id asc").Limit(rowLimit + 1).Find(&logs).Error
	if err != nil {
		return nil, false, errors.New("导出日志失败")
	}

	if len(logs) > rowLimit {
		logs = logs[:rowLimit]
		truncated = true
	}

	for start := 0; start < len(logs); start += logExportRefundChunk {
		end := min(start+logExportRefundChunk, len(logs))
		if err = enrichUsageRefundLogs(ctx, logs[start:end]); err != nil {
			return nil, false, errors.New("导出日志失败")
		}
	}

	return logs, truncated, nil
}

const (
	logExportTestUser  = 501
	logExportTestOther = 502
)

// setupLogExportBatchTest 灌入 n 条固定日志：只有 23 个不同的秒（同一秒内很多行）、
// 主键顺序与时间顺序不一致、多种类型与模型、夹杂别的用户的行，并给部分行配返还凭证。
func setupLogExportBatchTest(t *testing.T, n int) {
	t.Helper()
	db := useModelIntegrationTestDB(t, &Token{}, &Ability{}, &Log{}, &UsageRefundReceipt{})
	// 已知令牌名、已知模型名走等值过滤，其余走子串过滤，两条路径都要覆盖。
	require.NoError(t, db.Create(&Token{UserId: logExportTestUser, Key: "export-batch-token", Name: "team-alpha"}).Error)
	require.NoError(t, db.Create(&Ability{Group: "default", Model: "gpt-4o", ChannelId: 1, Enabled: true}).Error)

	models := []string{"gpt-4o-mini", "claude-sonnet", "", "gpt-4o"}
	tokens := []string{"team-alpha", "team-beta", ""}
	groups := []string{"default", "vip"}
	logs := make([]Log, 0, n)
	var receipts []UsageRefundReceipt
	for i := range n {
		userID := logExportTestUser
		if i%9 == 4 {
			userID = logExportTestOther
		}
		logType := LogTypeConsume
		if i%5 == 3 {
			logType = LogTypeError
		}
		if i%7 == 6 {
			logType = LogTypeRefund
		}
		row := Log{
			Id:                i + 1,
			UserId:            userID,
			Username:          "export-batch-user",
			CreatedAt:         1000 + int64((i*37)%23),
			Type:              logType,
			Content:           fmt.Sprintf("content-%d", i),
			ModelName:         models[i%len(models)],
			TokenName:         tokens[i%len(tokens)],
			Group:             groups[i%len(groups)],
			PromptTokens:      i * 3,
			CompletionTokens:  i * 5,
			UseTime:           i % 40,
			IsStream:          i%2 == 0,
			Quota:             i * 11,
			ChannelId:         i%3 + 1,
			TokenId:           7,
			RequestId:         fmt.Sprintf("req-%d", i),
			UpstreamRequestId: fmt.Sprintf("up-%d", i%10),
			Other:             fmt.Sprintf(`{"admin_info":{"use_channel":[%d]},"n":%d}`, i%3+1, i),
		}
		logs = append(logs, row)
		switch i % 6 {
		case 0:
			receipts = append(receipts, UsageRefundReceipt{SourceLogID: row.Id, BatchID: "batch-a", UserID: userID, Quota: i + 1, CreatedAt: 2000})
		case 1:
			// 凭证归属别的用户，导出时不能认。
			receipts = append(receipts, UsageRefundReceipt{SourceLogID: row.Id, BatchID: "batch-b", UserID: userID + 100, Quota: i + 1, CreatedAt: 2000})
		}
	}
	require.NoError(t, db.CreateInBatches(&logs, 500).Error)
	require.NoError(t, db.CreateInBatches(&receipts, 500).Error)
}

// requireSameExportRows 核对分批读到的行与旧实现逐行相同。旧实现读的是全字段，
// 这里先把导出用不到、新实现不读的列清掉再比（other 与上游请求 ID 现在要读，用来出计费明细）。
func requireSameExportRows(t *testing.T, want []*Log, got []*Log, msg string) {
	t.Helper()
	require.Len(t, got, len(want), msg)
	for i := range want {
		expected := *want[i]
		expected.Content = ""
		expected.Username = ""
		expected.TokenId = 0
		expected.Ip = ""
		expected.ChannelId = 0
		require.Equal(t, expected, *got[i], "%s: row %d", msg, i)
	}
}

func TestUserLogExportBatchesMatchSingleQuery(t *testing.T) {
	setupLogExportBatchTest(t, 140)

	filters := map[string]UserLogExportFilter{
		"all":              {UserId: logExportTestUser},
		"other user":       {UserId: logExportTestOther},
		"no rows":          {UserId: 999},
		"type":             {UserId: logExportTestUser, LogType: LogTypeConsume},
		"model substring":  {UserId: logExportTestUser, ModelName: "4o-mini"},
		"known model":      {UserId: logExportTestUser, ModelName: "gpt-4o"},
		"known token":      {UserId: logExportTestUser, TokenName: "team-alpha"},
		"token substring":  {UserId: logExportTestUser, TokenName: "beta"},
		"group":            {UserId: logExportTestUser, Group: "vip"},
		"request id":       {UserId: logExportTestUser, RequestId: "req-17"},
		"upstream request": {UserId: logExportTestUser, UpstreamRequestId: "up-3"},
		"time range":       {UserId: logExportTestUser, StartTimestamp: 1005, EndTimestamp: 1011},
		"one second":       {UserId: logExportTestUser, StartTimestamp: 1007, EndTimestamp: 1007},
		"combined":         {UserId: logExportTestUser, LogType: LogTypeConsume, ModelName: "claude", Group: "vip", StartTimestamp: 1002},
	}
	for name, f := range filters {
		all, _, err := legacyGetUserLogsForExportWithLimit(f, 100000, time.Minute)
		require.NoError(t, err, name)
		if name != "no rows" {
			require.NotEmpty(t, all, name)
		}
		// 上限：远大于行数、刚好等于行数、比行数少一行、只留一行。
		for _, rowLimit := range []int{100000, len(all), len(all) - 1, 1} {
			if rowLimit < 0 {
				continue
			}
			want, wantTruncated, err := legacyGetUserLogsForExportWithLimit(f, rowLimit, time.Minute)
			require.NoError(t, err, name)
			for _, batchSize := range []int{1, 2, 7, 50, 0} {
				msg := fmt.Sprintf("filter %q, row limit %d, batch size %d", name, rowLimit, batchSize)
				got, gotTruncated, err := collectUserLogsForExport(f, UserLogExportOptions{RowLimit: rowLimit, QueryTimeout: time.Minute, BatchSize: batchSize})
				require.NoError(t, err, msg)
				require.Equal(t, wantTruncated, gotTruncated, msg)
				requireSameExportRows(t, want, got, msg)
			}
		}
	}
}

func TestUserLogExportBatchBoundaries(t *testing.T) {
	setupLogExportBatchTest(t, 140)
	f := UserLogExportFilter{UserId: logExportTestUser}
	all, _, err := legacyGetUserLogsForExportWithLimit(f, 100000, time.Minute)
	require.NoError(t, err)
	rows := len(all)
	require.Greater(t, rows, 100)
	halves := []int{rows / 2, rows / 2}
	if rows%2 == 1 {
		halves = append(halves, 1)
	}

	cases := []struct {
		name      string
		filter    UserLogExportFilter
		rowLimit  int
		batchSize int
		wantSizes []int
		truncated bool
	}{
		{name: "rows equal to the batch size", filter: f, rowLimit: 100000, batchSize: rows, wantSizes: []int{rows}},
		{name: "rows equal to the batch size plus one", filter: f, rowLimit: 100000, batchSize: rows - 1, wantSizes: []int{rows - 1, 1}},
		{name: "rows one short of the batch size", filter: f, rowLimit: 100000, batchSize: rows + 1, wantSizes: []int{rows}},
		{name: "rows split into halves", filter: f, rowLimit: 100000, batchSize: rows / 2, wantSizes: halves},
		{name: "no rows", filter: UserLogExportFilter{UserId: 999}, rowLimit: 100000, batchSize: 10},
		{name: "rows equal to the limit", filter: f, rowLimit: rows, batchSize: rows, wantSizes: []int{rows}},
		{name: "rows equal to the limit in small batches", filter: f, rowLimit: rows, batchSize: rows - 1, wantSizes: []int{rows - 1, 1}},
		{name: "one row over the limit", filter: f, rowLimit: rows - 1, batchSize: rows, wantSizes: []int{rows - 1}, truncated: true},
		{name: "limit on a batch boundary", filter: f, rowLimit: rows - 1, batchSize: rows - 1, wantSizes: []int{rows - 1}, truncated: true},
		{name: "limit inside a later batch", filter: f, rowLimit: 25, batchSize: 10, wantSizes: []int{10, 10, 5}, truncated: true},
		{name: "limit of zero", filter: f, rowLimit: 0, batchSize: 10, truncated: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var sizes []int
			var got []*Log
			truncated, err := ForEachUserLogExportBatch(tc.filter, UserLogExportOptions{RowLimit: tc.rowLimit, QueryTimeout: time.Minute, BatchSize: tc.batchSize}, func(batch []*Log) error {
				sizes = append(sizes, len(batch))
				got = append(got, batch...)
				return nil
			})
			require.NoError(t, err)
			require.Equal(t, tc.truncated, truncated)
			require.Equal(t, tc.wantSizes, sizes)

			want, wantTruncated, err := legacyGetUserLogsForExportWithLimit(tc.filter, tc.rowLimit, time.Minute)
			require.NoError(t, err)
			require.Equal(t, wantTruncated, truncated)
			requireSameExportRows(t, want, got, tc.name)
		})
	}
}

// 每条路径的导出查询（含带游标的后续批）都走强制的有序索引：用户、渠道、分组三条路径不排序；
// 不限用户也不限渠道、分组时按时间窗读 (created_at, type)，窗口内允许小排序。
func TestLogExportQueriesUseOrderedIndexWithoutSort(t *testing.T) {
	setupLogExportBatchTest(t, 140)
	plain := LOG_DB
	t.Cleanup(func() { LOG_DB = plain })

	cases := []struct {
		name     string
		filter   UserLogExportFilter
		index    string
		sortFree bool
	}{
		{"user", UserLogExportFilter{UserId: logExportTestUser}, "idx_logs_user_created_id", true},
		{"user with model and group", UserLogExportFilter{UserId: logExportTestUser, ModelName: "gpt-4o", Group: "vip"}, "idx_logs_user_created_id", true},
		{"admin user and channel", UserLogExportFilter{Admin: true, UserId: logExportTestUser, ChannelId: 2}, "idx_logs_user_created_id", true},
		{"admin channel", UserLogExportFilter{Admin: true, ChannelId: 2, StartTimestamp: 990, EndTimestamp: 1030}, "idx_logs_channel_created_id", true},
		{"admin channel and group", UserLogExportFilter{Admin: true, ChannelId: 2, Group: "vip", StartTimestamp: 990, EndTimestamp: 1030}, "idx_logs_channel_created_id", true},
		{"admin group", UserLogExportFilter{Admin: true, Group: "vip", StartTimestamp: 990, EndTimestamp: 1030}, "idx_logs_group_created_id", true},
		{"admin all", UserLogExportFilter{Admin: true, StartTimestamp: 990, EndTimestamp: 1030}, "idx_created_at_type", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			recorder := &ddlRecorder{Interface: logger.Discard}
			LOG_DB = plain.Session(&gorm.Session{Logger: recorder})
			_, _, err := collectUserLogsForExport(tc.filter, UserLogExportOptions{RowLimit: 100000, QueryTimeout: time.Minute, BatchSize: 7, WindowSeconds: 10})
			LOG_DB = plain
			require.NoError(t, err)

			explained := 0
			for _, statement := range recorder.statements {
				if !strings.Contains(strings.ToUpper(statement), "FROM LOGS ") {
					continue
				}
				explained++
				rows, err := plain.Raw("EXPLAIN " + statement).Rows()
				require.NoError(t, err)
				columns, err := rows.Columns()
				require.NoError(t, err)
				for rows.Next() {
					values := make([]sql.NullString, len(columns))
					pointers := make([]any, len(columns))
					for i := range values {
						pointers[i] = &values[i]
					}
					require.NoError(t, rows.Scan(pointers...))
					plan := map[string]string{}
					for i, column := range columns {
						plan[strings.ToLower(column)] = values[i].String
					}
					require.Equal(t, tc.index, plan["key"], statement)
					if tc.sortFree {
						require.NotContains(t, plan["extra"], "filesort", statement)
					}
				}
				require.NoError(t, rows.Close())
			}
			require.Greater(t, explained, 1, "cursor batches must be explained too")
		})
	}
}

// 导出只读用得到的列，按游标续读而不是 OFFSET，并且每条语句都带 LIMIT。
func TestUserLogExportReadsOnlyExportColumns(t *testing.T) {
	setupLogExportBatchTest(t, 140)
	recorder := &ddlRecorder{Interface: logger.Discard}
	LOG_DB = LOG_DB.Session(&gorm.Session{Logger: recorder})

	got, truncated, err := collectUserLogsForExport(UserLogExportFilter{UserId: logExportTestUser}, UserLogExportOptions{RowLimit: 100000, QueryTimeout: time.Minute, BatchSize: 30})
	require.NoError(t, err)
	require.False(t, truncated)
	require.Greater(t, len(got), 100)
	for _, log := range got {
		require.Empty(t, log.Content)
		require.NotEmpty(t, log.Other, "other is read for the billing breakdown")
		require.Empty(t, log.Username)
		require.Zero(t, log.ChannelId)
		require.Equal(t, logExportTestUser, log.UserId)
	}

	logQueries := 0
	for _, statement := range recorder.statements {
		upper := strings.ToUpper(statement)
		require.True(t, strings.HasPrefix(strings.TrimSpace(upper), "SELECT"), "export must only read: %s", statement)
		if !strings.Contains(upper, "FROM LOGS ") {
			continue
		}
		logQueries++
		require.Contains(t, upper, "FROM LOGS FORCE INDEX (`IDX_LOGS_USER_CREATED_ID`)", statement)
		require.NotContains(t, upper, "CONTENT", statement)
		require.NotContains(t, upper, "CHANNEL_ID", statement)
		require.Contains(t, upper, "LOGS.OTHER", statement)
		require.NotContains(t, upper, "*", statement)
		require.NotContains(t, upper, "OFFSET", statement)
		require.Contains(t, upper, "LIMIT 30", statement)
		require.Contains(t, upper, "ORDER BY LOGS.CREATED_AT ASC, LOGS.ID ASC", statement)
	}
	// 每 30 行一批，最后一批不满即结束。
	require.Equal(t, len(got)/30+1, logQueries)
}

// 所有批次共用一个总超时：第一批之后耗尽期限，后面的批次不能再各自重新计时。
func TestUserLogExportSharesOneTimeoutAcrossBatches(t *testing.T) {
	setupLogExportBatchTest(t, 140)
	f := UserLogExportFilter{UserId: logExportTestUser}

	delivered := 0
	truncated, err := ForEachUserLogExportBatch(f, UserLogExportOptions{RowLimit: 100000, QueryTimeout: 500 * time.Millisecond, BatchSize: 10}, func(batch []*Log) error {
		if delivered == 0 {
			time.Sleep(800 * time.Millisecond)
		}
		delivered += len(batch)
		return nil
	})
	require.EqualError(t, err, "Failed to export logs")
	require.False(t, truncated)
	require.LessOrEqual(t, delivered, 10)

	_, _, err = collectUserLogsForExport(f, UserLogExportOptions{RowLimit: 100000, BatchSize: 10})
	require.EqualError(t, err, "Failed to export logs", "a zero timeout is already expired")
}

func TestUserLogExportStopsWhenHandlerFails(t *testing.T) {
	setupLogExportBatchTest(t, 140)
	sentinel := errors.New("writer failed")
	calls := 0
	truncated, err := ForEachUserLogExportBatch(UserLogExportFilter{UserId: logExportTestUser}, UserLogExportOptions{RowLimit: 100000, QueryTimeout: time.Minute, BatchSize: 10}, func([]*Log) error {
		calls++
		if calls == 2 {
			return sentinel
		}
		return nil
	})
	require.ErrorIs(t, err, sentinel)
	require.False(t, truncated)
	require.Equal(t, 2, calls)
}

// 导出期间写入的新日志不会进入本次导出：各批读的是同一份快照，与一条语句一次取回的结果相同。
func TestUserLogExportReadsOneSnapshot(t *testing.T) {
	setupLogExportBatchTest(t, 140)
	f := UserLogExportFilter{UserId: logExportTestUser}
	want, _, err := legacyGetUserLogsForExportWithLimit(f, 100000, time.Minute)
	require.NoError(t, err)

	inserted := false
	var got []*Log
	_, err = ForEachUserLogExportBatch(f, UserLogExportOptions{RowLimit: 100000, QueryTimeout: time.Minute, BatchSize: 20}, func(batch []*Log) error {
		got = append(got, batch...)
		if !inserted {
			inserted = true
			// 一条排在游标之后、一条排在游标之前。
			return LOG_DB.Create(&[]Log{
				{UserId: logExportTestUser, Type: LogTypeConsume, ModelName: "late", CreatedAt: 5000, RequestId: "late-after"},
				{UserId: logExportTestUser, Type: LogTypeConsume, ModelName: "late", CreatedAt: 1, RequestId: "late-before"},
			}).Error
		}
		return nil
	})
	require.NoError(t, err)
	requireSameExportRows(t, want, got, "snapshot")

	// 下一次导出能看到这两行。
	next, _, err := collectUserLogsForExport(f, UserLogExportOptions{RowLimit: 100000, QueryTimeout: time.Minute})
	require.NoError(t, err)
	require.Len(t, next, len(want)+2)
	require.Equal(t, "late-before", next[0].RequestId)
	require.Equal(t, "late-after", next[len(next)-1].RequestId)
}

func TestUserLogExportUsesListFilters(t *testing.T) {
	u, _, _ := setupUsageRefundTest(t)
	extra := []Log{
		{UserId: u.Id, Type: LogTypeConsume, ModelName: "gpt-4o-mini", TokenName: "team-alpha", UpstreamRequestId: "up-1", CreatedAt: 200, Quota: 3},
		{UserId: u.Id, Type: LogTypeConsume, ModelName: "gpt-4o-mini", TokenName: "team-beta", UpstreamRequestId: "up-2", CreatedAt: 201, Quota: 4},
		{UserId: u.Id, Type: LogTypeConsume, ModelName: "claude-sonnet", TokenName: "team-alpha", CreatedAt: 202, Quota: 5},
	}
	require.NoError(t, LOG_DB.Create(&extra).Error)

	cases := []UserLogExportFilter{
		{UserId: u.Id, ModelName: "4o-mini"},
		{UserId: u.Id, TokenName: "alpha"},
		{UserId: u.Id, UpstreamRequestId: "up-2"},
	}
	for _, f := range cases {
		listed, _, err := GetUserLogs(u.Id, f.LogType, 0, 0, f.ModelName, f.TokenName, 0, 100, "", "", f.UpstreamRequestId, NewLogSortOptions("", ""))
		require.NoError(t, err)
		exported, truncated, err := collectUserLogsForExport(f, SyncUserLogExportOptions())
		require.NoError(t, err)
		require.False(t, truncated)
		require.NotEmpty(t, listed)
		require.Len(t, exported, len(listed), "filter %+v", f)
	}
}

func TestUserLogExportMarksRefundedLogs(t *testing.T) {
	u, _, logs := setupUsageRefundTest(t)
	v, err := PreviewUsageRefund(context.Background(), 99, common.RoleRootUser, UsageRefundSelection{LogIDs: []int{logs[0].Id}, Reason: "test compensation"})
	require.NoError(t, err)
	_, err = ExecuteUsageRefund(context.Background(), v.ID, 99, common.RoleRootUser, v.Quota, v.Count)
	require.NoError(t, err)

	exported, _, err := collectUserLogsForExport(UserLogExportFilter{UserId: u.Id, LogType: LogTypeConsume}, SyncUserLogExportOptions())
	require.NoError(t, err)
	marked := 0
	for _, l := range exported {
		if l.RequestId == logs[0].RequestId {
			require.NotNil(t, l.UsageRefund)
			require.Equal(t, logs[0].Quota, l.UsageRefund.Quota)
			marked++
		} else {
			require.Nil(t, l.UsageRefund)
		}
	}
	require.Equal(t, 1, marked)
}

// 管理员导出：不带用户时跨全部用户，可按渠道筛，日志保留用户名（不读渠道 ID）；
// 用户自助导出忽略渠道条件，且没有用户 ID 时拒绝而不是导出全部。
func TestAdminLogExportSpansUsersAndChannels(t *testing.T) {
	setupLogExportBatchTest(t, 140)

	expected := func(where string, args ...any) []int {
		var ids []int
		require.NoError(t, LOG_DB.Model(&Log{}).Where(where, args...).Order("created_at asc, id asc").Pluck("id", &ids).Error)
		require.NotEmpty(t, ids, where)
		return ids
	}
	exportedIDs := func(logs []*Log) []int {
		ids := make([]int, 0, len(logs))
		for _, l := range logs {
			ids = append(ids, l.Id)
		}
		return ids
	}
	opts := UserLogExportOptions{RowLimit: 100000, QueryTimeout: time.Minute, BatchSize: 7, WindowSeconds: 4}
	// 日志时间在 1000..1022，区间两头留空窗口。
	const from, to = 990, 1030

	t.Run("all users in time order across windows and batches", func(t *testing.T) {
		want := expected("1 = 1")
		for _, window := range []int64{1, 4, 7, 3600} {
			for _, batch := range []int{1, 7, 50} {
				o := opts
				o.WindowSeconds, o.BatchSize = window, batch
				got, truncated, err := collectUserLogsForExport(UserLogExportFilter{Admin: true, StartTimestamp: from, EndTimestamp: to}, o)
				require.NoError(t, err)
				require.False(t, truncated)
				require.Equal(t, want, exportedIDs(got), "window %d, batch %d", window, batch)
			}
		}
		got, _, err := collectUserLogsForExport(UserLogExportFilter{Admin: true, StartTimestamp: from, EndTimestamp: to}, opts)
		require.NoError(t, err)
		users := map[int]bool{}
		for _, l := range got {
			users[l.UserId] = true
			require.Equal(t, "export-batch-user", l.Username)
			require.Zero(t, l.ChannelId, "the channel is not read: exports never contain it")
		}
		require.Len(t, users, 2)
	})

	t.Run("handle gets full batches across windows", func(t *testing.T) {
		var sizes []int
		_, err := ForEachUserLogExportBatch(UserLogExportFilter{Admin: true, StartTimestamp: from, EndTimestamp: to}, opts, func(logs []*Log) error {
			sizes = append(sizes, len(logs))
			return nil
		})
		require.NoError(t, err)
		for _, size := range sizes[:len(sizes)-1] {
			require.GreaterOrEqual(t, size, opts.BatchSize)
		}
	})

	t.Run("row limit holds across windows", func(t *testing.T) {
		want := expected("1 = 1")
		o := opts
		o.RowLimit = 30
		got, truncated, err := collectUserLogsForExport(UserLogExportFilter{Admin: true, StartTimestamp: from, EndTimestamp: to}, o)
		require.NoError(t, err)
		require.True(t, truncated)
		require.Equal(t, want[:30], exportedIDs(got))
	})

	t.Run("one channel across users", func(t *testing.T) {
		got, _, err := collectUserLogsForExport(UserLogExportFilter{Admin: true, ChannelId: 2, StartTimestamp: from, EndTimestamp: to}, opts)
		require.NoError(t, err)
		require.Equal(t, expected("channel_id = ?", 2), exportedIDs(got))
	})

	t.Run("all users needs a time range", func(t *testing.T) {
		for _, f := range []UserLogExportFilter{
			{Admin: true},
			{Admin: true, StartTimestamp: from},
			{Admin: true, StartTimestamp: to, EndTimestamp: from},
		} {
			_, _, err := collectUserLogsForExport(f, opts)
			require.EqualError(t, err, LogExportAllUsersNeedsRange)
		}
	})

	t.Run("channel, group and user combined", func(t *testing.T) {
		f := UserLogExportFilter{Admin: true, UserId: logExportTestUser, ChannelId: 3, Group: "vip"}
		got, _, err := collectUserLogsForExport(f, opts)
		require.NoError(t, err)
		require.Equal(t, expected("user_id = ? AND channel_id = ? AND "+logGroupCol+" = ?", logExportTestUser, 3, "vip"), exportedIDs(got))
	})

	t.Run("self export ignores the channel", func(t *testing.T) {
		withChannel, _, err := collectUserLogsForExport(UserLogExportFilter{UserId: logExportTestUser, ChannelId: 2}, opts)
		require.NoError(t, err)
		without, _, err := collectUserLogsForExport(UserLogExportFilter{UserId: logExportTestUser}, opts)
		require.NoError(t, err)
		require.Len(t, withChannel, len(without))
		for _, l := range withChannel {
			require.Zero(t, l.ChannelId)
			require.Empty(t, l.Username)
		}
	})

	t.Run("self export without a user is refused", func(t *testing.T) {
		_, _, err := collectUserLogsForExport(UserLogExportFilter{}, opts)
		require.Error(t, err)
	})
}

func TestSyncUserLogExportOptions(t *testing.T) {
	require.Equal(t, UserLogExportOptions{RowLimit: 100000, QueryTimeout: 30 * time.Second}, SyncUserLogExportOptions())
}

func TestEstimatedUserLogTotalKeepsNextPage(t *testing.T) {
	require.Equal(t, int64(21), estimatedUserLogTotal(0, 20, 20))
	require.Equal(t, int64(45), estimatedUserLogTotal(40, 20, 5))
	require.Equal(t, int64(0), estimatedUserLogTotal(0, 20, 0))
}
