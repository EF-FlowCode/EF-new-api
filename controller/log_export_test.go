package controller

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"eflow.local/new-api/common"
	"eflow.local/new-api/model"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func readExportCSV(t *testing.T, zr *zip.Reader, name string) [][]string {
	t.Helper()
	f, err := zr.Open(name)
	require.NoError(t, err)
	defer f.Close()
	raw, err := io.ReadAll(f)
	require.NoError(t, err)
	rows, err := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF}))).ReadAll()
	require.NoError(t, err)
	return rows
}

// buildUserLogsExportZip 把一组日志一次性交给导出写入器，供只关心单元格内容的用例使用。
func buildUserLogsExportZip(logs []*model.Log, truncated bool) ([]byte, error) {
	w, err := newUserLogsExportWriter(false)
	if err != nil {
		return nil, err
	}
	if err = w.writeLogs(logs); err != nil {
		return nil, err
	}
	return w.finish(truncated)
}

func TestUserLogsExportZipShowsRefundAndNetQuota(t *testing.T) {
	unit := int(common.GetQuotaPerUnit())
	logs := []*model.Log{
		{Type: model.LogTypeConsume, ModelName: "gpt", Quota: 3 * unit, UsageRefund: &model.UsageRefundLogMark{Quota: 2 * unit}},
		{Type: model.LogTypeConsume, ModelName: "gpt", Quota: unit},
	}
	zipBytes, err := buildUserLogsExportZip(logs, false)
	require.NoError(t, err)
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	require.NoError(t, err)

	detail := readExportCSV(t, zr, "使用明细.csv")
	require.Equal(t, "已返还额度(元)", detail[0][10])
	require.Equal(t, "2.000000", detail[1][10])
	require.Equal(t, "0.000000", detail[2][10])

	summary := readExportCSV(t, zr, "消费汇总.csv")
	require.Equal(t, []string{"已返还(元)合计", "净消费(元)合计"}, summary[0][5:])
	total := summary[len(summary)-1]
	require.Equal(t, "总计", total[0])
	require.Equal(t, []string{"4.000000", "2.000000", "2.000000"}, total[4:])
}

func TestCSVSafeText(t *testing.T) {
	tests := map[string]string{
		"":                    "",
		"gpt-4o":              "gpt-4o",
		"my key":              "my key",
		"a=b":                 "a=b",
		"=HYPERLINK(\"x\")":   "'=HYPERLINK(\"x\")",
		"+1+1":                "'+1+1",
		"-2+3":                "'-2+3",
		"@SUM(A1)":            "'@SUM(A1)",
		"\t=1+1":              "'\t=1+1",
		"\r=1+1":              "'\r=1+1",
		"'=already quoted":    "'=already quoted",
		"中文名称":                "中文名称",
		"＝全角等号不是公式":           "＝全角等号不是公式",
		"req-20260101-abcdef": "req-20260101-abcdef",
	}
	for input, want := range tests {
		require.Equal(t, want, csvSafeText(input), "input %q", input)
	}
}

// 同步导出和离线导出共用同一个导出写入器，这里覆盖两条路径的输出。
func TestUserLogsExportZipNeutralizesFormulaCells(t *testing.T) {
	unit := int(common.GetQuotaPerUnit())
	logs := []*model.Log{
		{
			Type:      model.LogTypeConsume,
			ModelName: "=cmd|' /C calc'!A0",
			Group:     "+group",
			TokenName: "@SUM(1+1)",
			RequestId: "-2+3",
			Quota:     unit,
			// 返还大于消费时净消费为负数，数字列不能被加上单引号。
			UsageRefund: &model.UsageRefundLogMark{Quota: 2 * unit},
		},
		{Type: model.LogTypeConsume, ModelName: "gpt-4o", Group: "default", TokenName: "my key", RequestId: "req-1", Quota: unit},
	}
	zipBytes, err := buildUserLogsExportZip(logs, false)
	require.NoError(t, err)
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	require.NoError(t, err)

	detail := readExportCSV(t, zr, "使用明细.csv")
	require.Equal(t, "'=cmd|' /C calc'!A0", detail[1][2])
	require.Equal(t, "'+group", detail[1][3])
	require.Equal(t, "'@SUM(1+1)", detail[1][4])
	require.Equal(t, "'-2+3", detail[1][11])
	require.Equal(t, []string{"gpt-4o", "default", "my key"}, detail[2][2:5])
	require.Equal(t, "req-1", detail[2][11])

	summary := readExportCSV(t, zr, "消费汇总.csv")
	require.Equal(t, "'=cmd|' /C calc'!A0", summary[1][0])
	require.Equal(t, "-1.000000", summary[1][6], "numeric columns stay numeric")
	require.Equal(t, "gpt-4o", summary[2][0])
}

func TestAdminLogExportFilterFromQuery(t *testing.T) {
	gin.SetMode(gin.TestMode)
	parse := func(query string) (*httptest.ResponseRecorder, model.UserLogExportFilter, bool) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/log/export"+query, nil)
		c.Set("id", 1)
		filter, ok := adminLogExportFilterFromQuery(c)
		return w, filter, ok
	}

	for _, query := range []string{"?user_id=0", "?user_id=-3", "?user_id=abc"} {
		w, _, ok := parse(query)
		require.False(t, ok, query)
		require.Contains(t, w.Body.String(), "用户 ID", query)
	}
	for _, query := range []string{"?channel=0", "?channel=-1", "?channel=abc"} {
		w, _, ok := parse(query)
		require.False(t, ok, query)
		require.Contains(t, w.Body.String(), "渠道 ID", query)
	}

	// 用户留空 = 全部用户，不能退回成发起人自己；此时必须带时间段。
	_, filter, ok := parse("?channel=81&group=vip&start_timestamp=100&end_timestamp=200")
	require.True(t, ok)
	require.Equal(t, model.UserLogExportFilter{Admin: true, ChannelId: 81, Group: "vip", StartTimestamp: 100, EndTimestamp: 200}, filter)

	for _, query := range []string{"?channel=81", "?start_timestamp=100", "?start_timestamp=200&end_timestamp=100"} {
		w, _, ok := parse(query)
		require.False(t, ok, query)
		require.Contains(t, w.Body.String(), "时间", query)
	}
}

func TestUserLogsExportZipAdminColumns(t *testing.T) {
	unit := int(common.GetQuotaPerUnit())
	logs := []*model.Log{{
		Type: model.LogTypeConsume, UserId: 7, Username: "=alice", ModelName: "gpt", Group: "vip",
		ChannelId: 81, TokenName: "key", Quota: unit, RequestId: "req-1",
	}}
	read := func(admin bool) [][]string {
		w, err := newUserLogsExportWriter(admin)
		require.NoError(t, err)
		require.NoError(t, w.writeLogs(logs))
		zipBytes, err := w.finish(false)
		require.NoError(t, err)
		zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
		require.NoError(t, err)
		return readExportCSV(t, zr, "使用明细.csv")
	}

	admin := read(true)
	require.Equal(t, []string{"时间", "类型", "用户ID", "用户名", "模型", "分组", "渠道ID", "Token名称"}, admin[0][:8])
	require.Equal(t, []string{"7", "'=alice", "gpt", "vip", "81", "key"}, admin[1][2:8])
	require.Len(t, admin[1], len(admin[0]))

	self := read(false)
	require.Equal(t, []string{"时间", "类型", "模型", "分组", "Token名称"}, self[0][:5])
	require.Len(t, self[0], 12)
	require.NotContains(t, self[1], "81")
}

func TestExportFilename(t *testing.T) {
	start := time.Date(2026, 11, 25, 0, 0, 0, 0, time.Local).Unix()
	end := time.Date(2026, 11, 25, 23, 59, 59, 0, time.Local).Unix()
	cases := map[string]model.UserLogExportFilter{
		"usage-logs-12-20261125-20261125.zip":      {UserId: 12, StartTimestamp: start, EndTimestamp: end},
		"usage-logs-all-20261125-20261125.zip":     {Admin: true, StartTimestamp: start, EndTimestamp: end},
		"usage-logs-all-ch81-20261125-20261125.zip": {Admin: true, ChannelId: 81, StartTimestamp: start, EndTimestamp: end},
		"usage-logs-12-ch81-20261125-20261125.zip":  {Admin: true, UserId: 12, ChannelId: 81, StartTimestamp: start, EndTimestamp: end},
	}
	for want, filter := range cases {
		require.Equal(t, want, exportFilename(filter))
	}
}
