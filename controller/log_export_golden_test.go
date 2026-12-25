package controller

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"eflow.local/new-api/common"
	"eflow.local/new-api/internal/testdb"
	"eflow.local/new-api/model"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// 导出产物基线。固定数据集经同步导出 handler 生成 ZIP，逐文件核对四份 CSV 的字节数与 SHA-256。
//
// 基线值在 2026-12-06 导出改成四份 CSV（计费过程、充值明细、对账汇总、价格说明）时重新记录；
// 分批读取与一次取回全部行的结果逐字节相同由 log_export_stream_test.go 核对。之后对导出读取与
// 写出方式的任何改动都必须保持这些值不变：文件名、列顺序、行顺序、数字格式、汇总数值只要有一处
// 不同，哈希就会变。

const (
	logExportFixtureUser  = 7001
	logExportFixtureOther = 7002
	// 2026-01-01 00:00:00 UTC
	logExportFixtureBase = int64(1767225600)
	// 时间散布在这么多秒内，平均每秒约 5 行，行号顺序与时间顺序不一致。
	logExportFixtureSpread = 17000
	// 这一秒内聚集了约四分之一的行，分批游标必须能在同一秒内续读。
	logExportFixtureHotSecond = 900
)

var (
	logExportFixtureModels = []string{
		"gpt-4o", "claude-sonnet-4", "", "=cmd|' /C calc'!A0", "通义千问-max",
		"gemini-2.5-pro", `o3,mini "quoted"`, "+plus-model", "line\nbreak",
	}
	logExportFixtureGroups = []string{"default", "vip", "+group", "", "1_vip_china"}
	logExportFixtureTokens = []string{"my key", "@SUM(1+1)", "报销专用", "", "-neg", "team,alpha"}
)

// logExportFixtureRow 按行号算出一条固定的日志，不依赖随机数与自增主键。
func logExportFixtureRow(i int) model.Log {
	userID := logExportFixtureUser
	if i%11 == 5 {
		userID = logExportFixtureOther
	}
	createdAt := logExportFixtureBase + int64((i*7919)%logExportFixtureSpread)
	if i%4 == 1 {
		createdAt = logExportFixtureBase + logExportFixtureHotSecond
	}
	logType := model.LogTypeConsume
	switch i % 13 {
	case 9:
		logType = model.LogTypeError
	case 10:
		logType = model.LogTypeRefund
	case 11:
		logType = model.LogTypeTopup
	case 12:
		logType = model.LogTypeSystem
	}
	if i%97 == 0 {
		logType = model.LogTypeManage
	}
	if i%401 == 0 {
		logType = model.LogTypeUnknown
	}
	quota := (i * 7717) % 3000000
	if i%17 == 0 {
		quota = 0
	}
	requestID := fmt.Sprintf("req-%06d", i)
	if i%29 == 0 {
		requestID = fmt.Sprintf("-dash-%d", i)
	}
	if i%31 == 0 {
		requestID = ""
	}
	return model.Log{
		Id:               i + 1,
		UserId:           userID,
		Username:         "fixture",
		CreatedAt:        createdAt,
		Type:             logType,
		Content:          strings.Repeat("内容", 20) + strconv.Itoa(i),
		ModelName:        logExportFixtureModels[i%len(logExportFixtureModels)],
		Group:            logExportFixtureGroups[i%len(logExportFixtureGroups)],
		TokenName:        logExportFixtureTokens[i%len(logExportFixtureTokens)],
		PromptTokens:     (i * 37) % 100000,
		CompletionTokens: (i * 91) % 50000,
		UseTime:          i % 120,
		IsStream:         i%3 == 0,
		Quota:            quota,
		ChannelId:        i%7 + 1,
		TokenId:          i%5 + 1,
		RequestId:        requestID,
		Other:            logExportFixtureOtherJSON(i),
	}
}

// logExportFixtureOtherJSON 给日志配不同形态的 other：只有模型倍率的旧日志、带补全 / 缓存 / 分组倍率的旧日志、
// 带结算明细 billing_breakdown 与会话指纹的新日志；都带管理员字段（导出不能输出）。
func logExportFixtureOtherJSON(i int) string {
	switch i % 3 {
	case 1:
		return fmt.Sprintf(`{"admin_info":{"use_channel":[%d],"channel_affinity":{"rule_name":"r","key_source":"gjson","key_path":"prompt_cache_key","key_fp":"fp%06d"}},"model_ratio":1.25,"completion_ratio":8,"cache_tokens":%d,"cache_ratio":0.1,"group_ratio":0.5,"user_group_ratio":-1,"n":%d}`, i%7+1, i%1000, i%500, i)
	case 2:
		p := (i * 37) % 100000
		quota := (i * 7717) % 3000000
		if i%17 == 0 {
			quota = 0
		}
		return fmt.Sprintf(`{"admin_info":{"use_channel":[%d]},"billing_breakdown":{"v":1,"mode":"ratio","model_ratio":1,"items":[{"key":"p","label":"Input","qty":%d,"unit":"tokens","price":2,"per":1000000,"ratio":1,"amount":%g}],"subtotal":%g,"group_ratio":1,"total":%g,"quota_per_unit":500000,"quota":%d,"session":{"fp":"bd%06d","source":"会话 ID"}},"n":%d}`,
			i%7+1, p, float64(p)*2/1e6, float64(p)*2/1e6, float64(p)*2/1e6, quota, i%1000, i)
	}
	return fmt.Sprintf(`{"admin_info":{"use_channel":[%d]},"model_ratio":1.5,"n":%d}`, i%7+1, i)
}

// logExportFixtureReceipt 给部分日志配返还凭证：正常返还、返还额大于消费额、
// 非消费类型上的凭证、归属别的用户的凭证（后两种导出时必须忽略）。
func logExportFixtureReceipt(row model.Log) (model.UsageRefundReceipt, bool) {
	i := row.Id - 1
	receipt := model.UsageRefundReceipt{
		SourceLogID: row.Id,
		BatchID:     fmt.Sprintf("batch-%d", i%3),
		UserID:      row.UserId,
		Quota:       row.Quota / 2,
		CreatedAt:   row.CreatedAt + 60,
	}
	switch {
	case i%190 == 0:
		receipt.Quota = row.Quota + 5
	case i%19 == 0:
	case i%19 == 7:
		receipt.UserID = row.UserId + 100
	case i%13 == 9 && i%5 == 0:
	default:
		return receipt, false
	}
	return receipt, true
}

// useLogExportFixture 建隔离库并灌入 n 条固定日志（含别的用户的行）、返还凭证与几笔支付订单。
func useLogExportFixture(t *testing.T, n int) *gorm.DB {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db := testdb.OpenMySQL8(t, &model.Log{}, &model.UsageRefundReceipt{}, &model.TopUp{}, &model.Redemption{}, &model.User{})
	oldDB, oldLogDB := model.DB, model.LOG_DB
	oldLocal := time.Local
	oldUnit := common.GetQuotaPerUnit()
	model.DB, model.LOG_DB = db, db
	time.Local = time.UTC
	require.NoError(t, common.SetQuotaPerUnit(500000))
	t.Cleanup(func() {
		model.DB, model.LOG_DB = oldDB, oldLogDB
		time.Local = oldLocal
		require.NoError(t, common.SetQuotaPerUnit(oldUnit))
	})

	logs := make([]model.Log, 0, n)
	var receipts []model.UsageRefundReceipt
	for i := range n {
		row := logExportFixtureRow(i)
		logs = append(logs, row)
		if receipt, ok := logExportFixtureReceipt(row); ok {
			receipts = append(receipts, receipt)
		}
	}
	if len(logs) > 0 {
		require.NoError(t, db.CreateInBatches(&logs, 2000).Error)
	}
	if len(receipts) > 0 {
		require.NoError(t, db.CreateInBatches(&receipts, 2000).Error)
	}
	require.NoError(t, db.Create(&[]model.TopUp{
		{UserId: logExportFixtureUser, Amount: 50, Money: 50, TradeNo: "fixture-1", PaymentMethod: "alipay", CreateTime: logExportFixtureBase + 10, CompleteTime: logExportFixtureBase + 11, Status: common.TopUpStatusSuccess},
		{UserId: logExportFixtureUser, Amount: 20, Money: 20, TradeNo: "fixture-2", PaymentMethod: "wxpay", CreateTime: logExportFixtureBase + 3000, CompleteTime: logExportFixtureBase + 3001, Status: common.TopUpStatusSuccess},
		{UserId: logExportFixtureUser, Amount: 30, Money: 30, TradeNo: "fixture-pending", PaymentMethod: "alipay", CreateTime: logExportFixtureBase + 20, Status: common.TopUpStatusPending},
		{UserId: logExportFixtureOther, Amount: 40, Money: 40, TradeNo: "fixture-other", PaymentMethod: "alipay", CreateTime: logExportFixtureBase + 30, CompleteTime: logExportFixtureBase + 31, Status: common.TopUpStatusSuccess},
	}).Error)
	return db
}

type exportZipEntry struct {
	name string
	data []byte
}

func readExportZipEntries(t *testing.T, zipBytes []byte) []exportZipEntry {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	require.NoError(t, err)
	entries := make([]exportZipEntry, 0, len(zr.File))
	for _, f := range zr.File {
		rc, err := f.Open()
		require.NoError(t, err)
		data, err := io.ReadAll(rc)
		require.NoError(t, err)
		require.NoError(t, rc.Close())
		entries = append(entries, exportZipEntry{name: f.Name, data: data})
	}
	return entries
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// runSyncLogExport 走同步导出 handler 的出口函数，返回响应。
func runSyncLogExport(t *testing.T, filter model.UserLogExportFilter) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/log/self/export", nil)
	c.Set("id", filter.UserId)
	writeUserLogsExport(c, filter)
	return w
}

type logExportGoldenFile struct {
	bytes  int
	sha256 string
}

// logExportGolden 是四份 CSV 的字节数与 SHA-256，顺序：使用明细、充值明细、对账汇总、价格说明。
type logExportGolden [4]logExportGoldenFile

var logExportEntryNames = []string{"使用明细.csv", "充值明细.csv", "对账汇总.csv", "价格说明.csv"}

func requireLogExportGolden(t *testing.T, w *httptest.ResponseRecorder, want logExportGolden) []exportZipEntry {
	t.Helper()
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.Equal(t, "application/zip", w.Header().Get("Content-Type"), w.Body.String())
	require.Equal(t, strconv.Itoa(w.Body.Len()), w.Header().Get("Content-Length"))

	entries := readExportZipEntries(t, w.Body.Bytes())
	require.Len(t, entries, 4)
	var got logExportGolden
	for i, e := range entries {
		require.Equal(t, logExportEntryNames[i], e.name)
		got[i] = logExportGoldenFile{bytes: len(e.data), sha256: sha256Hex(e.data)}
	}
	require.Equal(t, want, got, "export output differs from the recorded baseline: %#v", got)
	return entries
}

// 基线说明：2026-12-06 导出改为四份 CSV（计费过程、充值明细、对账、价格说明）时重新记录。
// 之后对导出读取与写出方式的任何改动都必须保持这些值不变。
func TestUserLogsExportMatchesRecordedBaselineMySQL(t *testing.T) {
	// 112000 行里约 101800 行属于被导出的用户，超过同步导出的 10 万行上限。
	useLogExportFixture(t, 112000)

	t.Run("time range spanning several batches", func(t *testing.T) {
		w := runSyncLogExport(t, model.UserLogExportFilter{
			UserId:         logExportFixtureUser,
			StartTimestamp: logExportFixtureBase,
			EndTimestamp:   logExportFixtureBase + 1999,
		})
		entries := requireLogExportGolden(t, w, logExportGolden{
			{bytes: 12996020, sha256: "4b3199f10f928fae05998fc7d36e8dbd13b236540ff49b4cebae4b69361a2c07"},
			{bytes: 190, sha256: "32d9bf850a0912d862769d0d97f385a8438281c862d7fa3bf0de8054905ef978"},
			{bytes: 2039, sha256: "47d7544e29ab6455c5c5c4e5be5a4c78996b34aa32aa2b522dd55e2f6e96deff"},
			{bytes: 9284, sha256: "236f23f140114dfe5d742517c363929a88d4d7dc1909aa0926868a3cb152ca6f"},
		})
		require.Equal(t, `attachment; filename="usage-logs-7001-20260101-20260101.zip"`, w.Header().Get("Content-Disposition"))
		require.NotContains(t, string(entries[2].data), "单次上限")
		require.Contains(t, string(entries[1].data), "fixture-1")
		require.NotContains(t, string(entries[1].data), "fixture-2")
		detail := readExportCSV(t, mustZipReader(t, w.Body.Bytes()), "使用明细.csv")
		// 表头 + 34435 条记录，其中约 2.5 万条落在同一秒内。
		require.Len(t, detail, 34436)
	})

	t.Run("more rows than the limit are truncated", func(t *testing.T) {
		w := runSyncLogExport(t, model.UserLogExportFilter{
			UserId:         logExportFixtureUser,
			StartTimestamp: logExportFixtureBase,
			EndTimestamp:   logExportFixtureBase + logExportFixtureSpread,
		})
		entries := requireLogExportGolden(t, w, logExportGolden{
			{bytes: 37722774, sha256: "a04969e5d967e8ce38e880b7b1cfd140ebee618390bb545ce008aa5027d4cfac"},
			{bytes: 269, sha256: "11c88cc9274fd4b2cf53e87ee5bb76edb1ed1dcbaea226ec8ac1a4431573feef"},
			{bytes: 2193, sha256: "1cf27db9a32cfd70fb402191153f242b6669b81088f299f5e7085388ae55a6e8"},
			{bytes: 9708, sha256: "8cbdd56959703f0f5adf689c8f5ed5fe6dbdcc987ad22f238963d23c6d4cc6ad"},
		})
		// 表头 + 10 万条记录（模型名里有换行，按 CSV 记录数而不是按行数核对）。
		detail := readExportCSV(t, mustZipReader(t, w.Body.Bytes()), "使用明细.csv")
		require.Len(t, detail, 100001)
		require.Contains(t, string(entries[2].data), "注：导出已达单次上限 100000 条，仅含时间最早的部分，请缩小时间范围分批导出")
	})
}

func mustZipReader(t *testing.T, zipBytes []byte) *zip.Reader {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	require.NoError(t, err)
	return zr
}
