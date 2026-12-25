package controller

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/csv"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"eflow.local/new-api/common"
	"eflow.local/new-api/constant"
	"eflow.local/new-api/model"
	"eflow.local/new-api/pkg/billingbreakdown"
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
	reader := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})))
	reader.FieldsPerRecord = -1
	rows, err := reader.ReadAll()
	require.NoError(t, err)
	return rows
}

// buildUserLogsExportZip 把一组日志（与充值明细）一次性交给导出写入器，供只关心单元格内容的用例使用。
func buildUserLogsExportZip(filter model.UserLogExportFilter, logs []*model.Log, truncated bool, recharges ...model.RechargeExportRow) ([]byte, error) {
	w, err := newUserLogsExportWriter(filter)
	if err != nil {
		return nil, err
	}
	if err = w.writeLogs(logs); err != nil {
		return nil, err
	}
	return w.finish(truncated, recharges, false)
}

type exportSheets struct {
	detail, recharge, reconcile, prices [][]string
}

func readExportSheets(t *testing.T, zipBytes []byte) exportSheets {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	require.NoError(t, err)
	names := make([]string, 0, len(zr.File))
	for _, f := range zr.File {
		names = append(names, f.Name)
	}
	require.Equal(t, []string{"使用明细.csv", "充值明细.csv", "对账汇总.csv", "价格说明.csv"}, names)
	return exportSheets{
		detail:    readExportCSV(t, zr, "使用明细.csv"),
		recharge:  readExportCSV(t, zr, "充值明细.csv"),
		reconcile: readExportCSV(t, zr, "对账汇总.csv"),
		prices:    readExportCSV(t, zr, "价格说明.csv"),
	}
}

// cell 按表头名取一行的单元格。
func cell(t *testing.T, header, row []string, name string) string {
	t.Helper()
	for i, h := range header {
		if h == name {
			return row[i]
		}
	}
	t.Fatalf("column %q not found in %v", name, header)
	return ""
}

func selfFilter() model.UserLogExportFilter { return model.UserLogExportFilter{UserId: 1} }

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	require.NoError(t, err)
	return string(raw)
}

func TestUserLogsExportZipShowsRefundAndNetQuota(t *testing.T) {
	unit := int(common.GetQuotaPerUnit())
	logs := []*model.Log{
		{Type: model.LogTypeConsume, ModelName: "gpt", Quota: 3 * unit, UsageRefund: &model.UsageRefundLogMark{Quota: 2 * unit}},
		{Type: model.LogTypeConsume, ModelName: "gpt", Quota: unit},
		{Type: model.LogTypeRefund, ModelName: "gpt", Quota: 2 * unit},
	}
	zipBytes, err := buildUserLogsExportZip(selfFilter(), logs, false)
	require.NoError(t, err)
	s := readExportSheets(t, zipBytes)

	h := s.detail[0]
	require.Equal(t, "2.000000", cell(t, h, s.detail[1], "已返还额度(元)"))
	require.Contains(t, cell(t, h, s.detail[1], "复核说明"), "已返还 2.000000 元")
	require.Equal(t, "0.000000", cell(t, h, s.detail[2], "已返还额度(元)"))

	summary := s.reconcile
	require.Equal(t, []string{"消费金额(元)合计", "已返还(元)合计", "净消费(元)合计"}, summary[0][6:9])
	require.Equal(t, "gpt", summary[1][0])
	require.Equal(t, "2", summary[1][1], "only consume rows are counted")
	total := summary[2]
	require.Equal(t, "总计", total[0])
	require.Equal(t, []string{"4.000000", "2.000000", "2.000000"}, total[6:9])

	values := map[string]string{}
	for _, row := range summary {
		if len(row) >= 2 {
			values[row[0]] = row[1]
		}
	}
	require.Equal(t, "4.000000", values["期间消费合计"])
	require.Equal(t, "2.000000", values["期间返还合计"])
	require.Equal(t, "-2.000000", values["期间净变化"])
	require.Equal(t, "", values["期初、期末余额"])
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
			Type:              model.LogTypeConsume,
			ModelName:         "=cmd|' /C calc'!A0",
			Group:             "+group",
			TokenName:         "@SUM(1+1)",
			RequestId:         "-2+3",
			UpstreamRequestId: "=up",
			Quota:             unit,
			// 返还大于消费时净消费为负数，数字列不能被加上单引号。
			UsageRefund: &model.UsageRefundLogMark{Quota: 2 * unit},
		},
		{Type: model.LogTypeConsume, ModelName: "gpt-4o", Group: "default", TokenName: "my key", RequestId: "req-1", Quota: unit},
	}
	zipBytes, err := buildUserLogsExportZip(selfFilter(), logs, false)
	require.NoError(t, err)
	s := readExportSheets(t, zipBytes)

	h := s.detail[0]
	require.Equal(t, "'=cmd|' /C calc'!A0", cell(t, h, s.detail[1], "模型"))
	require.Equal(t, "'+group", cell(t, h, s.detail[1], "分组"))
	require.Equal(t, "'@SUM(1+1)", cell(t, h, s.detail[1], "Token名称"))
	require.Equal(t, "'-2+3", cell(t, h, s.detail[1], "RequestID"))
	require.Equal(t, "'=up", cell(t, h, s.detail[1], "上游请求ID"))
	require.Equal(t, "gpt-4o", cell(t, h, s.detail[2], "模型"))
	require.Equal(t, "req-1", cell(t, h, s.detail[2], "RequestID"))

	require.Equal(t, "'=cmd|' /C calc'!A0", s.reconcile[1][0])
	require.Equal(t, "-1.000000", s.reconcile[1][8], "numeric columns stay numeric")
	require.Equal(t, "gpt-4o", s.reconcile[2][0])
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
		require.Contains(t, w.Body.String(), "Invalid user ID", query)
	}
	for _, query := range []string{"?channel=0", "?channel=-1", "?channel=abc"} {
		w, _, ok := parse(query)
		require.False(t, ok, query)
		require.Contains(t, w.Body.String(), "Invalid channel ID", query)
	}

	// 用户留空 = 全部用户，不能退回成发起人自己；此时必须带时间段。
	_, filter, ok := parse("?channel=81&group=vip&start_timestamp=100&end_timestamp=200")
	require.True(t, ok)
	require.Equal(t, model.UserLogExportFilter{Admin: true, ChannelId: 81, Group: "vip", StartTimestamp: 100, EndTimestamp: 200}, filter)

	for _, query := range []string{"?channel=81", "?start_timestamp=100", "?start_timestamp=200&end_timestamp=100"} {
		w, _, ok := parse(query)
		require.False(t, ok, query)
		require.Contains(t, w.Body.String(), model.LogExportAllUsersNeedsRange, query)
	}
}

// 管理员导出与用户自助导出输出完全相同；只有导出全部用户时多出用户 ID、用户名两列。
func TestUserLogsExportAdminMatchesSelfExport(t *testing.T) {
	unit := int(common.GetQuotaPerUnit())
	logs := func() []*model.Log {
		return []*model.Log{{
			Type: model.LogTypeConsume, UserId: 7, Username: "=alice", ModelName: "gpt", Group: "vip",
			ChannelId: 81, TokenName: "key", Quota: unit, RequestId: "req-1",
			Other: `{"model_ratio":1,"completion_ratio":2,"group_ratio":1}`,
		}}
	}
	read := func(filter model.UserLogExportFilter) exportSheets {
		zipBytes, err := buildUserLogsExportZip(filter, logs(), false)
		require.NoError(t, err)
		return readExportSheets(t, zipBytes)
	}

	self := read(model.UserLogExportFilter{UserId: 7})
	adminOne := read(model.UserLogExportFilter{Admin: true, UserId: 7})
	require.Equal(t, self, adminOne)
	require.Equal(t, []string{"时间", "类型", "模型", "分组", "Token名称"}, self.detail[0][:5])
	require.NotContains(t, strings.Join(self.detail[0], ","), "渠道")

	all := read(model.UserLogExportFilter{Admin: true, StartTimestamp: 1, EndTimestamp: 2})
	require.Equal(t, []string{"时间", "类型", "用户ID", "用户名", "模型"}, all.detail[0][:5])
	require.Equal(t, []string{"7", "'=alice", "gpt"}, all.detail[1][2:5])
	withoutUser := append(append([]string{}, all.detail[1][:2]...), all.detail[1][4:]...)
	require.Equal(t, self.detail[1], withoutUser)
	for _, row := range all.detail[1:] {
		require.NotContains(t, row, "81")
	}
}

func TestExportFilename(t *testing.T) {
	start := time.Date(2026, 11, 25, 0, 0, 0, 0, time.Local).Unix()
	end := time.Date(2026, 11, 25, 23, 59, 59, 0, time.Local).Unix()
	cases := map[string]model.UserLogExportFilter{
		"usage-logs-12-20261125-20261125.zip":  {UserId: 12, StartTimestamp: start, EndTimestamp: end},
		"usage-logs-all-20261125-20261125.zip": {Admin: true, ChannelId: 81, StartTimestamp: start, EndTimestamp: end},
	}
	for want, filter := range cases {
		require.Equal(t, want, exportFilename(filter))
	}
	require.Equal(t, "usage-logs-12-20261125-20261125.zip", exportFilename(model.UserLogExportFilter{Admin: true, UserId: 12, ChannelId: 81, StartTimestamp: start, EndTimestamp: end}))
}

func exprB64(expr string) string { return base64.StdEncoding.EncodeToString([]byte(expr)) }

// 各种计费方式：按公式复算金额等于实际扣费（容忍 1 额度的取整误差），对不上的有复核说明。
func TestUserLogsExportRecomputesEachBillingMode(t *testing.T) {
	oldUnit := common.GetQuotaPerUnit()
	require.NoError(t, common.SetQuotaPerUnit(500000))
	t.Cleanup(func() { require.NoError(t, common.SetQuotaPerUnit(oldUnit)) })
	qpu := common.GetQuotaPerUnit()
	settled := func(b *billingbreakdown.Breakdown, quota int) string {
		b.Finish(quota, qpu)
		return mustJSON(t, map[string]any{billingbreakdown.OtherKey: b, "cache_tokens": 1000})
	}
	ratioNew := &billingbreakdown.Breakdown{
		Mode: billingbreakdown.ModeRatio, ModelRatio: 1.25, GroupRatio: 0.5,
		Items: []billingbreakdown.Item{
			billingbreakdown.RatioTokenItem("p", "Input", 4000, 1.25, 1, qpu),
			billingbreakdown.RatioTokenItem("c", "Output", 200, 1.25, 8, qpu),
			billingbreakdown.RatioTokenItem("cr", "Cache Read", 1000, 1.25, 0.1, qpu),
		},
		Session: &billingbreakdown.Session{Fingerprint: "1a2b3c4d", Source: "prompt_cache_key"},
	}
	// (4000 + 200×8 + 1000×0.1) × 1.25 × 0.5 = 3562.5 → 3563
	cases := []struct {
		name       string
		log        model.Log
		mode       string
		consistent bool
		noteHas    string
		source     string
		missing    bool
	}{
		{name: "settled ratio", log: model.Log{PromptTokens: 5000, CompletionTokens: 200, Quota: 3563, Other: settled(ratioNew, 3563)}, mode: "按量（倍率）", consistent: true, source: "结算记录"},
		{name: "settled tiered", log: model.Log{PromptTokens: 300000, Quota: 1080000, Other: settled(&billingbreakdown.Breakdown{
			Mode: billingbreakdown.ModeTieredExpr, Tier: "long_context", GroupRatio: 0.6,
			Items:       []billingbreakdown.Item{billingbreakdown.TokenItem("p", "Input", 300000, 6)},
			Multipliers: []billingbreakdown.Factor{{Key: "time", Label: "Time-based pricing", Value: 2}},
		}, 1080000)}, mode: "表达式/阶梯", consistent: true, source: "结算记录"},
		{name: "settled per call", log: model.Log{Quota: 144000, Other: settled(&billingbreakdown.Breakdown{
			Mode: billingbreakdown.ModePerCall, ModelPrice: 0.12, GroupRatio: 0.8,
			Items: []billingbreakdown.Item{billingbreakdown.CountItem("per_call", "Per-call", billingbreakdown.UnitCalls, 1, 0.12, 1)},
			Post:  []billingbreakdown.Factor{{Key: "n", Label: "Price parameter: n", Value: 3}},
		}, 144000)}, mode: "按次", consistent: true, source: "结算记录"},
		{name: "settled with input estimated", log: model.Log{Quota: 3563, Other: func() string {
			b := *ratioNew
			b.Flags = []string{billingbreakdown.FlagInputEstimated}
			return settled(&b, 3563)
		}()}, mode: "按量（倍率）", consistent: true, noteHas: "输入用量为本地估算", source: "结算记录"},
		{name: "settled no usage", log: model.Log{Quota: 0, Other: settled(&billingbreakdown.Breakdown{
			Mode: billingbreakdown.ModeRatio, GroupRatio: 1, Adjust: billingbreakdown.AdjustNoUsage,
			Items: []billingbreakdown.Item{billingbreakdown.RatioTokenItem("p", "Input", 100, 1, 1, qpu)},
		}, 0)}, mode: "按量（倍率）", consistent: true, noteHas: "本次不扣费", source: "结算记录"},
		{name: "legacy ratio from the shared fixture", log: model.Log{ModelName: "kimi-k2.6", PromptTokens: 3754, CompletionTokens: 1970, Quota: 7227,
			Other: `{"model_ratio":3.25,"completion_ratio":4.153846153846154,"cache_tokens":1024,"cache_ratio":0.2,"group_ratio":0.2,"image":true,"image_output":2706,"image_ratio":1,"model_price":-1,"user_group_ratio":-1}`},
			mode: "按量（倍率）", consistent: true, noteHas: "旧日志", source: "旧日志重建"},
		{name: "legacy tiered", log: model.Log{ModelName: "claude-x", PromptTokens: 300000, CompletionTokens: 10, Quota: 900113,
			Other: mustJSON(t, map[string]any{"billing_mode": "tiered_expr", "matched_tier": "long_context", "claude": true, "group_ratio": 1, "expr_b64": exprB64(`len <= 200000 ? tier("standard", p * 3 + c * 15) : tier("long_context", p * 6 + c * 22.5)`)})},
			mode: "表达式/阶梯", consistent: true, source: "旧日志重建"},
		{name: "legacy per call", log: model.Log{ModelName: "mj", Quota: 40000, Other: `{"model_price":0.1,"group_ratio":0.8}`}, mode: "按次", consistent: true, source: "旧日志重建"},
		{name: "legacy audio seconds", log: model.Log{ModelName: "paraformer", PromptTokens: 30, Quota: 30, Other: `{"billing_mode":"audio_seconds","model_ratio":1,"group_ratio":1}`}, mode: "按音频秒数", consistent: true, noteHas: "秒数", source: "旧日志重建"},
		{name: "legacy task settle", log: model.Log{Quota: 600, Other: `{"is_task":true,"pre_consumed_quota":400,"actual_quota":1000,"group_ratio":1}`}, mode: "任务结算", consistent: true, source: "旧日志重建"},
		{name: "legacy with unrecorded surcharge", log: model.Log{ModelName: "gpt", PromptTokens: 1000, Quota: 9000,
			Other: `{"model_ratio":1,"completion_ratio":1,"group_ratio":1}`},
			mode: "按量（倍率）", consistent: false, noteHas: "按公式复算与实际扣费不一致", source: "旧日志重建"},
		{name: "legacy anomaly flag", log: model.Log{ModelName: "gpt", PromptTokens: 1000, Quota: 1000, BillingAnomaly: constant.BillingAnomalyInputEstimated,
			Other: `{"model_ratio":1,"completion_ratio":1,"group_ratio":1}`},
			mode: "按量（倍率）", consistent: true, noteHas: "输入用量为本地估算", source: "旧日志重建"},
		{name: "legacy without billing fields", log: model.Log{ModelName: "gpt", Quota: 10, Other: `{}`}, mode: "", noteHas: "旧日志缺少模型倍率或按次价格，无法复算", source: "无"},
		{name: "legacy without group ratio is not guessed", log: model.Log{ModelName: "gpt", PromptTokens: 1000, Quota: 1000, Other: `{"model_ratio":1}`}, mode: "按量（倍率）", noteHas: "旧日志缺少分组倍率，无法复算", source: "旧日志重建", missing: true},
		{name: "legacy expression without the expression", log: model.Log{ModelName: "gpt", PromptTokens: 1000, Quota: 1000, Other: `{"billing_mode":"tiered_expr","matched_tier":"base","group_ratio":1}`}, mode: "", noteHas: "旧日志缺少计费表达式，无法复算", source: "无"},
	}
	logs := make([]*model.Log, 0, len(cases))
	for i := range cases {
		l := cases[i].log
		if l.Type == 0 {
			l.Type = model.LogTypeConsume
		}
		logs = append(logs, &l)
	}
	zipBytes, err := buildUserLogsExportZip(selfFilter(), logs, false)
	require.NoError(t, err)
	s := readExportSheets(t, zipBytes)
	h := s.detail[0]
	for i, tc := range cases {
		row := s.detail[i+1]
		require.Equal(t, tc.mode, cell(t, h, row, "计费方式"), tc.name)
		require.Equal(t, tc.source, cell(t, h, row, "计费明细来源"), tc.name)
		notes := cell(t, h, row, "复核说明")
		if tc.noteHas != "" {
			require.Contains(t, notes, tc.noteHas, tc.name)
		}
		if tc.mode == "" {
			require.Empty(t, cell(t, h, row, "按公式复算金额(元)"), tc.name)
			continue
		}
		if tc.missing {
			require.Empty(t, cell(t, h, row, "按公式复算金额(元)"), "%s: no guessed amount", tc.name)
			require.Empty(t, cell(t, h, row, "计费过程"), tc.name)
			continue
		}
		if tc.source == "旧日志重建" {
			require.Contains(t, notes, "旧日志按当时记录重建", tc.name)
		}
		require.NotEmpty(t, cell(t, h, row, "计费过程"), tc.name)
		require.NotEmpty(t, cell(t, h, row, "按公式复算金额(元)"), tc.name)
		if tc.consistent {
			require.NotContains(t, notes, "不一致", tc.name)
		} else {
			require.Contains(t, notes, "不一致", tc.name)
		}
	}
	first := s.detail[1]
	require.Equal(t, "1000", cell(t, h, first, "缓存读取Tokens"))
	require.Equal(t, "0.007125", cell(t, h, first, "按公式复算金额(元)"))
	require.Equal(t, "0.000000", cell(t, h, first, "复算差额(元)"), "rounding difference below 1 quota")
	require.Equal(t, "1a2b3c4d", cell(t, h, first, "会话指纹"))
	require.Equal(t, "prompt_cache_key", cell(t, h, first, "指纹来源"))
	require.Equal(t, "1.25", cell(t, h, first, "模型倍率"))
	require.Equal(t, "0.5", cell(t, h, first, "分组倍率"))
	require.Contains(t, cell(t, h, first, "单价明细"), "输入 2.5元/百万tokens")
	// 计费过程与日志详情口径一致：逐项「数量 × 单价 = 金额」，最后乘分组倍率。
	require.Equal(t,
		"输入 4,000 tokens × 2.5元/百万tokens = 0.01元；输出 200 tokens × 20元/百万tokens = 0.004元；"+
			"缓存读取 1,000 tokens × 0.25元/百万tokens = 0.00025元；0.01425元 × 分组倍率 0.5 = 0.007125元",
		cell(t, h, first, "计费过程"))

	// 价格说明列出本期出现的价格组合与计费方式说明。
	require.Equal(t, []string{"模型", "分组", "计费方式", "匹配档位", "模型倍率", "按次单价(元)", "分组倍率", "倍率说明", "单价明细", "出现次数"}, s.prices[0])
	joined := ""
	for _, row := range s.prices {
		joined += strings.Join(row, ",") + "\n"
	}
	require.Contains(t, joined, "long_context")
	require.Contains(t, joined, "名词,说明")
	require.Contains(t, joined, "会话指纹")
}
