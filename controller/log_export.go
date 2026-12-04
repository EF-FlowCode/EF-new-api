package controller

// eflow: 普通用户自助导出使用日志（报账用）。
// 输出一个 ZIP，内含两份 UTF-8 BOM 的 CSV：
//   使用明细.csv —— 逐条调用记录
//   消费汇总.csv —— 按模型聚合 + 总计
// 复用 /api/log/self 同款筛选参数；纯标准库，不引新依赖（少给 eflow rebase 添负担）。

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"eflow.local/new-api/common"
	"eflow.local/new-api/model"

	"github.com/gin-gonic/gin"
)

var logTypeLabelZh = map[int]string{
	model.LogTypeUnknown: "未知",
	model.LogTypeTopup:   "充值",
	model.LogTypeConsume: "消费",
	model.LogTypeManage:  "管理",
	model.LogTypeSystem:  "系统",
	model.LogTypeError:   "错误",
	model.LogTypeRefund:  "退款",
}

// quotaToYuan 把内部额度换算成金额（元）。本站汇率 1元=1美元，
// 口径与前端日志列展示完全一致：amount = quota / QuotaPerUnit。
func quotaToYuan(quota int) string {
	quotaPerUnit := common.GetQuotaPerUnit()
	if quotaPerUnit <= 0 {
		return "0"
	}
	return strconv.FormatFloat(float64(quota)/quotaPerUnit, 'f', 6, 64)
}

// csvSafeText 防止表格软件把用户可控的文本当成公式执行：以 = + - @ 制表符 回车开头的单元格
// 前置一个单引号。只用于文本列（模型、分组、Token 名称、RequestID），数字列不经过这里。
func csvSafeText(value string) string {
	if value == "" {
		return value
	}
	switch value[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + value
	}
	return value
}

// createCSVWithBOM 在 zip 里新建一个条目并写入 UTF-8 BOM（保证 Excel 打开中文不乱码），
// 返回往该条目写 CSV 的 writer。调用方写完后必须 Flush 并检查 Error；zip 同一时刻
// 只能写最新建的条目，所以上一个条目写完才能建下一个。
// Flags 0x800 = 通用位 11，声明条目名为 UTF-8，否则 Windows 资源管理器
// 按 GBK 解中文文件名（「使用明细.csv」会乱码）。
func createCSVWithBOM(zw *zip.Writer, name string) (*csv.Writer, error) {
	w, err := zw.CreateHeader(&zip.FileHeader{
		Name:   name,
		Method: zip.Deflate,
		Flags:  0x800,
	})
	if err != nil {
		return nil, err
	}
	if _, err = w.Write([]byte{0xEF, 0xBB, 0xBF}); err != nil {
		return nil, err
	}
	return csv.NewWriter(w), nil
}

func ExportUserLogs(c *gin.Context) {
	writeUserLogsExport(c, userLogExportFilterFromQuery(c))
}

// ExportLogsForUser 超级管理员导出使用日志：指定用户或全部用户，可按渠道筛，
// 明细比用户自助导出多用户与渠道列。路由挂 RootAuth：普通管理员只能导出自己的。
func ExportLogsForUser(c *gin.Context) {
	filter, ok := adminLogExportFilterFromQuery(c)
	if !ok {
		return
	}
	writeUserLogsExport(c, filter)
}

// adminLogExportFilterFromQuery 解析超级管理员导出参数，其余筛选与用户自助导出同名：
//   - user_id 不填导出全部用户（此时必须带 start_timestamp 与 end_timestamp）；填了必须是存在的用户。
//   - channel 只有这里接受（用户自助导出不解析），不填不限渠道，填了必须是正整数。
func adminLogExportFilterFromQuery(c *gin.Context) (model.UserLogExportFilter, bool) {
	userId := 0
	if raw := c.Query("user_id"); raw != "" {
		id, err := strconv.Atoi(raw)
		if err != nil || id <= 0 {
			common.ApiErrorMsg(c, "用户 ID 不正确，留空则导出全部用户")
			return model.UserLogExportFilter{}, false
		}
		if _, err := model.GetUserById(id, false); err != nil {
			common.ApiErrorMsg(c, "用户不存在")
			return model.UserLogExportFilter{}, false
		}
		userId = id
	}
	channelId := 0
	if raw := c.Query("channel"); raw != "" {
		id, err := strconv.Atoi(raw)
		if err != nil || id <= 0 {
			common.ApiErrorMsg(c, "渠道 ID 不正确，留空则不限渠道")
			return model.UserLogExportFilter{}, false
		}
		channelId = id
	}
	filter := userLogExportFilterFromQuery(c)
	filter.UserId = userId
	filter.Admin = true
	filter.ChannelId = channelId
	// 不限用户时按时间窗分段读，必须有明确的区间（离线导出也要在入队前挡住）。
	if userId == 0 && (filter.StartTimestamp <= 0 || filter.EndTimestamp < filter.StartTimestamp) {
		common.ApiErrorMsg(c, model.LogExportAllUsersNeedsRange)
		return model.UserLogExportFilter{}, false
	}
	return filter, true
}

func writeUserLogsExport(c *gin.Context, filter model.UserLogExportFilter) {
	// ZIP 先完整写进内存（压缩后很小）再回传：出错时还没有向客户端写过任何字节，仍能返回 JSON 错误。
	export, err := buildUserLogsExport(filter, model.SyncUserLogExportOptions())
	if err != nil {
		common.ApiError(c, err)
		return
	}

	filename := exportFilename(filter)
	c.Header("Content-Disposition", "attachment; filename=\""+filename+"\"")
	c.Header("Content-Type", "application/zip")
	c.Header("Content-Length", strconv.Itoa(len(export.zip)))
	c.Data(http.StatusOK, "application/zip", export.zip)
}

// userLogExportFilterFromQuery 按 /api/log/self 列表同名参数解析导出筛选，
// 同步与离线导出共用。
func userLogExportFilterFromQuery(c *gin.Context) model.UserLogExportFilter {
	logType, _ := strconv.Atoi(c.Query("type"))
	startTimestamp, _ := strconv.ParseInt(c.Query("start_timestamp"), 10, 64)
	endTimestamp, _ := strconv.ParseInt(c.Query("end_timestamp"), 10, 64)
	return model.UserLogExportFilter{
		UserId:            c.GetInt("id"),
		LogType:           logType,
		StartTimestamp:    startTimestamp,
		EndTimestamp:      endTimestamp,
		TokenName:         c.Query("token_name"),
		ModelName:         c.Query("model_name"),
		Group:             c.Query("group"),
		RequestId:         c.Query("request_id"),
		UpstreamRequestId: c.Query("upstream_request_id"),
	}
}

// exportFilename 生成导出 ZIP 的文件名，带导出范围（用户 ID 或 all、渠道）与时间区间标签。
func exportFilename(filter model.UserLogExportFilter) string {
	rangeTag := time.Now().Format("20060102")
	if filter.StartTimestamp != 0 && filter.EndTimestamp != 0 {
		rangeTag = time.Unix(filter.StartTimestamp, 0).Format("20060102") + "-" + time.Unix(filter.EndTimestamp, 0).Format("20060102")
	}
	scope := "all"
	if filter.UserId > 0 {
		scope = strconv.Itoa(filter.UserId)
	}
	if filter.Admin && filter.ChannelId > 0 {
		scope += "-ch" + strconv.Itoa(filter.ChannelId)
	}
	return fmt.Sprintf("usage-logs-%s-%s.zip", scope, rangeTag)
}

// userLogsExport 是一次导出的结果。
type userLogsExport struct {
	zip       []byte // 报账 ZIP（明细 + 汇总两份 CSV）
	rows      int    // 明细行数
	truncated bool   // 是否触达行数上限被截断
}

// userLogsExportPackError 标记写 ZIP 阶段的失败，让调用方能与查询失败区分开
// （离线导出对两者发不同的失败邮件）。错误文本就是底层错误的文本。
type userLogsExportPackError struct{ err error }

func (e *userLogsExportPackError) Error() string { return e.err.Error() }
func (e *userLogsExportPackError) Unwrap() error { return e.err }

// buildUserLogsExport 按筛选条件分批读日志、边读边写成报账 ZIP。同步下载（ExportUserLogs）
// 与离线发邮件（ExportUserLogsAsync）共用，只是 opts 里的行数上限和超时不同，保证两条
// 路径输出格式完全一致。内存里只有当前这一批日志、按模型累加的汇总和压缩后的 ZIP，
// 与导出行数基本无关。
func buildUserLogsExport(filter model.UserLogExportFilter, opts model.UserLogExportOptions) (*userLogsExport, error) {
	w, err := newUserLogsExportWriter(filter.Admin)
	if err != nil {
		return nil, &userLogsExportPackError{err}
	}
	var packErr error
	truncated, err := model.ForEachUserLogExportBatch(filter, opts, func(logs []*model.Log) error {
		packErr = w.writeLogs(logs)
		return packErr
	})
	if packErr != nil {
		return nil, &userLogsExportPackError{packErr}
	}
	if err != nil {
		return nil, err
	}
	zipBytes, err := w.finish(truncated)
	if err != nil {
		return nil, &userLogsExportPackError{err}
	}
	return &userLogsExport{zip: zipBytes, rows: w.total.count, truncated: truncated}, nil
}

// userLogsExportAgg 是汇总表一行的累加值。
type userLogsExportAgg struct {
	count, prompt, completion, quota, refunded int
}

// userLogsExportWriter 把日志逐批写进报账 ZIP：明细行随到随写（不留全部行的切片），
// 汇总在写明细的同时按模型累加，finish 时再写汇总表并收尾。
type userLogsExportWriter struct {
	buf    bytes.Buffer
	zw     *zip.Writer
	detail *csv.Writer
	// admin 为 true 时明细多出用户 ID、用户名、渠道 ID 三列（只有超级管理员导出）。
	admin bool
	// 汇总按模型聚合，order 记模型首次出现的顺序（汇总表按这个顺序输出）。
	summary map[string]*userLogsExportAgg
	order   []string
	total   userLogsExportAgg
}

// newUserLogsExportWriter 建好 ZIP 与明细表条目并写入表头。
func newUserLogsExportWriter(admin bool) (*userLogsExportWriter, error) {
	w := &userLogsExportWriter{admin: admin, summary: make(map[string]*userLogsExportAgg)}
	w.zw = zip.NewWriter(&w.buf)
	detail, err := createCSVWithBOM(w.zw, "使用明细.csv")
	if err != nil {
		return nil, err
	}
	w.detail = detail
	if err = w.detail.Write(w.detailRow(
		[]string{"时间", "类型"},
		[]string{"用户ID", "用户名"},
		[]string{"模型", "分组"},
		[]string{"渠道ID"},
		[]string{"Token名称", "输入Tokens", "输出Tokens", "用时(秒)", "是否流式", "消费金额(元)", "已返还额度(元)", "RequestID"},
	)); err != nil {
		return nil, err
	}
	return w, nil
}

// detailRow 拼出明细表一行：用户自助导出列序不变，管理员导出在类型后插入用户列、
// 分组后插入渠道列。
func (w *userLogsExportWriter) detailRow(head, user, mid, channel, tail []string) []string {
	row := append([]string{}, head...)
	if w.admin {
		row = append(row, user...)
	}
	row = append(row, mid...)
	if w.admin {
		row = append(row, channel...)
	}
	return append(row, tail...)
}

// writeLogs 把一批日志追加到明细表，并计入汇总。写完后不再引用这批日志。
func (w *userLogsExportWriter) writeLogs(logs []*model.Log) error {
	for _, l := range logs {
		stream := "否"
		if l.IsStream {
			stream = "是"
		}
		refunded := 0
		if l.UsageRefund != nil {
			refunded = l.UsageRefund.Quota
		}
		if err := w.detail.Write(w.detailRow(
			[]string{time.Unix(l.CreatedAt, 0).Format("2006-01-02 15:04:05"), logTypeLabelZh[l.Type]},
			[]string{strconv.Itoa(l.UserId), csvSafeText(l.Username)},
			[]string{csvSafeText(l.ModelName), csvSafeText(l.Group)},
			[]string{strconv.Itoa(l.ChannelId)},
			[]string{
				csvSafeText(l.TokenName),
				strconv.Itoa(l.PromptTokens),
				strconv.Itoa(l.CompletionTokens),
				strconv.Itoa(l.UseTime),
				stream,
				quotaToYuan(l.Quota),
				quotaToYuan(refunded),
				csvSafeText(l.RequestId),
			},
		)); err != nil {
			return err
		}

		key := l.ModelName
		if key == "" {
			key = "(无模型)"
		}
		a := w.summary[key]
		if a == nil {
			a = &userLogsExportAgg{}
			w.summary[key] = a
			w.order = append(w.order, key)
		}
		a.count++
		a.prompt += l.PromptTokens
		a.completion += l.CompletionTokens
		a.quota += l.Quota
		a.refunded += refunded

		w.total.count++
		w.total.prompt += l.PromptTokens
		w.total.completion += l.CompletionTokens
		w.total.quota += l.Quota
		w.total.refunded += refunded
	}
	return nil
}

// finish 收尾明细表、写入汇总表并关闭 ZIP，返回 ZIP 的字节。只能调用一次。
func (w *userLogsExportWriter) finish(truncated bool) ([]byte, error) {
	w.detail.Flush()
	if err := w.detail.Error(); err != nil {
		return nil, err
	}

	summaryRows := [][]string{{
		"模型", "调用次数", "输入Tokens合计", "输出Tokens合计", "消费金额(元)合计", "已返还(元)合计", "净消费(元)合计",
	}}
	for _, k := range w.order {
		a := w.summary[k]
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
		strconv.Itoa(w.total.count),
		strconv.Itoa(w.total.prompt),
		strconv.Itoa(w.total.completion),
		quotaToYuan(w.total.quota),
		quotaToYuan(w.total.refunded),
		quotaToYuan(w.total.quota - w.total.refunded),
	})
	if truncated {
		summaryRows = append(summaryRows, []string{
			fmt.Sprintf("注：导出已达单次上限 %d 条，仅含时间最早的部分，请缩小时间范围分批导出", w.total.count),
			"", "", "", "", "", "",
		})
	}

	summary, err := createCSVWithBOM(w.zw, "消费汇总.csv")
	if err != nil {
		return nil, err
	}
	if err = summary.WriteAll(summaryRows); err != nil {
		return nil, err
	}
	if err = summary.Error(); err != nil {
		return nil, err
	}
	if err = w.zw.Close(); err != nil {
		return nil, err
	}
	return w.buf.Bytes(), nil
}
