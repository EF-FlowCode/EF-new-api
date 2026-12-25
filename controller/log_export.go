package controller

// eflow: 使用日志导出（报账、复核用），用户自助导出与超级管理员导出输出完全相同。
// 输出一个 ZIP，内含四份 UTF-8 BOM 的 CSV：
//   使用明细.csv —— 逐条记录，含缓存 / 图片 / 音频用量、计费方式与单价、计费过程、
//                   按公式复算金额、复核说明、会话指纹
//   充值明细.csv —— 期间内的支付订单、兑换码、管理员加减额度、签到、赠送等
//   对账汇总.csv —— 按模型汇总消费，以及期间充值、消费、返还合计与净变化（不做期初、期末余额）
//   价格说明.csv —— 本期出现的模型、分组的单价与倍率，以及各计费方式的说明
// 复用 /api/log/self 同款筛选参数；纯标准库，不引新依赖（少给 eflow rebase 添负担）。
// 任何上游信息（渠道、上游模型名、上游价格、admin_info 除会话指纹外的内容）都不写进导出。

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"fmt"
	"net/http"
	"strconv"
	"strings"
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
// 前置一个单引号。只用于文本列（模型、分组、Token 名称、RequestID 等），数字列不经过这里。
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

func writeCSVEntry(zw *zip.Writer, name string, rows [][]string) error {
	w, err := createCSVWithBOM(zw, name)
	if err != nil {
		return err
	}
	if err = w.WriteAll(rows); err != nil {
		return err
	}
	return w.Error()
}

func ExportUserLogs(c *gin.Context) {
	writeUserLogsExport(c, userLogExportFilterFromQuery(c))
}

// ExportLogsForUser 超级管理员导出使用日志：指定用户或全部用户，可按渠道筛。输出与用户自助导出
// 相同，只在导出全部用户时多出用户 ID、用户名两列用来区分行。路由挂 RootAuth。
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
			common.ApiErrorT(c, "Invalid user ID. Leave it empty to export all users")
			return model.UserLogExportFilter{}, false
		}
		if _, err := model.GetUserById(id, false); err != nil {
			common.ApiErrorT(c, "User does not exist")
			return model.UserLogExportFilter{}, false
		}
		userId = id
	}
	channelId := 0
	if raw := c.Query("channel"); raw != "" {
		id, err := strconv.Atoi(raw)
		if err != nil || id <= 0 {
			common.ApiErrorT(c, "Invalid channel ID. Leave it empty to include all channels")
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
		common.ApiErrorT(c, model.LogExportAllUsersNeedsRange)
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

// exportFilename 生成导出 ZIP 的文件名，带导出范围（用户 ID 或 all）与时间区间标签。
// 渠道筛选不写进文件名（导出里不出现渠道信息）。
func exportFilename(filter model.UserLogExportFilter) string {
	rangeTag := time.Now().Format("20060102")
	if filter.StartTimestamp != 0 && filter.EndTimestamp != 0 {
		rangeTag = time.Unix(filter.StartTimestamp, 0).Format("20060102") + "-" + time.Unix(filter.EndTimestamp, 0).Format("20060102")
	}
	scope := "all"
	if filter.UserId > 0 {
		scope = strconv.Itoa(filter.UserId)
	}
	return fmt.Sprintf("usage-logs-%s-%s.zip", scope, rangeTag)
}

// userLogsExport 是一次导出的结果。
type userLogsExport struct {
	zip       []byte // 报账 ZIP（四份 CSV）
	rows      int    // 明细行数
	truncated bool   // 明细是否触达行数上限被截断
}

// userLogsExportPackError 标记写 ZIP 阶段的失败，让调用方能与查询失败区分开
// （离线导出对两者发不同的失败邮件）。错误文本就是底层错误的文本。
type userLogsExportPackError struct{ err error }

func (e *userLogsExportPackError) Error() string { return e.err.Error() }
func (e *userLogsExportPackError) Unwrap() error { return e.err }

// buildUserLogsExport 按筛选条件分批读日志、边读边写成报账 ZIP，再读充值明细写其余三份表。
// 同步下载（ExportUserLogs）与离线发邮件（ExportUserLogsAsync）共用，只是 opts 里的行数上限和
// 超时不同，保证两条路径输出格式完全一致。内存里只有当前这一批日志、按模型与价格累加的汇总、
// 充值明细（有上限）和压缩后的 ZIP，与导出行数基本无关。
func buildUserLogsExport(filter model.UserLogExportFilter, opts model.UserLogExportOptions) (*userLogsExport, error) {
	w, err := newUserLogsExportWriter(filter)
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
	recharges, rechargeTruncated, err := model.ListRechargeExportRows(filter, opts)
	if err != nil {
		return nil, err
	}
	zipBytes, err := w.finish(truncated, recharges, rechargeTruncated)
	if err != nil {
		return nil, &userLogsExportPackError{err}
	}
	return &userLogsExport{zip: zipBytes, rows: w.total.count, truncated: truncated}, nil
}

// userLogsExportAgg 是对账汇总按模型一行的累加值（只统计消费类型的记录）。
type userLogsExportAgg struct {
	count, prompt, completion, quota, refunded int
	cacheRead, cacheWrite                      int64
	consistent, needReview                     int
}

// priceAgg 是价格说明的一行。
type priceAgg struct {
	model, group, mode, tier, modelRatio, perCallPrice, groupRatio, groupRatioKind, detail string
	count                                                                                  int
}

// priceAggLimit 价格说明最多列出的不同价格组合数，超出不再新增（计数仍累加到已有组合）。
const priceAggLimit = 5000

// userLogsExportWriter 把日志逐批写进报账 ZIP：明细行随到随写（不留全部行的切片），
// 汇总与价格说明在写明细的同时累加，finish 时再写其余三份表并收尾。
type userLogsExportWriter struct {
	buf    bytes.Buffer
	zw     *zip.Writer
	detail *csv.Writer
	filter model.UserLogExportFilter
	// userColumns 为 true 时明细与充值明细多出用户 ID、用户名两列（只有超级管理员导出全部用户）。
	userColumns bool
	// 汇总按模型聚合，order 记模型首次出现的顺序（汇总表按这个顺序输出）。
	summary map[string]*userLogsExportAgg
	order   []string
	total   userLogsExportAgg
	// 对账用：消费类型、退款类型记录的额度合计。
	consumeQuota, refundQuota int
	prices                    map[string]*priceAgg
	priceOrder                []string
	priceTruncated            bool
}

var detailHeader = []string{
	"模型", "分组", "Token名称", "RequestID", "上游请求ID", "是否流式", "用时(秒)",
	"输入Tokens", "输出Tokens", "缓存读取Tokens", "缓存写入Tokens(5分钟)", "缓存写入Tokens(1小时)",
	"缓存写入Tokens(12小时)", "缓存写入Tokens(未细分)", "图片输入Tokens", "图片输出Tokens",
	"音频输入Tokens", "音频输出Tokens", "联网搜索次数",
	"计费方式", "匹配档位", "模型倍率", "按次单价(元)", "分组倍率", "倍率说明", "单价明细",
	"计费过程", "按公式复算金额(元)", "消费金额(元)", "复算差额(元)", "已返还额度(元)",
	"复核说明", "计费明细来源", "会话指纹", "指纹来源",
}

// newUserLogsExportWriter 建好 ZIP 与明细表条目并写入表头。
func newUserLogsExportWriter(filter model.UserLogExportFilter) (*userLogsExportWriter, error) {
	w := &userLogsExportWriter{
		filter:      filter,
		userColumns: filter.Admin && filter.UserId == 0,
		summary:     make(map[string]*userLogsExportAgg),
		prices:      make(map[string]*priceAgg),
	}
	w.zw = zip.NewWriter(&w.buf)
	detail, err := createCSVWithBOM(w.zw, "使用明细.csv")
	if err != nil {
		return nil, err
	}
	w.detail = detail
	if err = w.detail.Write(w.withUser([]string{"时间", "类型"}, []string{"用户ID", "用户名"}, detailHeader)); err != nil {
		return nil, err
	}
	return w, nil
}

// withUser 拼出一行：不限用户导出时在 head 后插入用户列。
func (w *userLogsExportWriter) withUser(head, user, tail []string) []string {
	row := append([]string{}, head...)
	if w.userColumns {
		row = append(row, user...)
	}
	return append(row, tail...)
}

// writeLogs 把一批日志追加到明细表，并计入汇总与价格说明。写完后不再引用这批日志。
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
		r := reviewLog(l)
		if err := w.detail.Write(w.withUser(
			[]string{time.Unix(l.CreatedAt, 0).Format("2006-01-02 15:04:05"), logTypeLabelZh[l.Type]},
			[]string{strconv.Itoa(l.UserId), csvSafeText(l.Username)},
			[]string{
				csvSafeText(l.ModelName),
				csvSafeText(l.Group),
				csvSafeText(l.TokenName),
				csvSafeText(l.RequestId),
				csvSafeText(l.UpstreamRequestId),
				stream,
				strconv.Itoa(l.UseTime),
				strconv.Itoa(l.PromptTokens),
				strconv.Itoa(l.CompletionTokens),
				r.cacheRead, r.cache5m, r.cache1h, r.cache12h, r.cacheOther,
				r.imageIn, r.imageOut, r.audioIn, r.audioOut, r.webSearch,
				r.mode, csvSafeText(r.tier), r.modelRatio, r.perCallPrice, r.groupRatio, r.groupRatioKind,
				csvSafeText(r.priceDetail), csvSafeText(r.process), r.recomputed,
				quotaToYuan(l.Quota), r.diff, quotaToYuan(refunded),
				r.notes, r.source, csvSafeText(r.sessionFP), r.sessionSource,
			},
		)); err != nil {
			return err
		}

		w.total.count++
		switch l.Type {
		case model.LogTypeConsume:
			w.consumeQuota += l.Quota
		case model.LogTypeRefund:
			w.refundQuota += l.Quota
		}
		if l.Type != model.LogTypeConsume {
			continue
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
		for _, agg := range []*userLogsExportAgg{a, &w.total} {
			agg.prompt += l.PromptTokens
			agg.completion += l.CompletionTokens
			agg.quota += l.Quota
			agg.refunded += refunded
			agg.cacheRead += r.cacheReadTokens
			agg.cacheWrite += r.cacheWriteTokens
			if r.reviewable && r.consistent {
				agg.consistent++
			} else {
				agg.needReview++
			}
		}
		a.count++
		w.addPrice(l, r)
	}
	return nil
}

func (w *userLogsExportWriter) addPrice(l *model.Log, r logReview) {
	if r.mode == "" {
		return
	}
	key := strings.Join([]string{l.ModelName, l.Group, r.priceKeyMode, r.tier, r.modelRatio, r.perCallPrice, r.groupRatio, r.groupRatioKind, r.priceDetail}, "\x00")
	if p, ok := w.prices[key]; ok {
		p.count++
		return
	}
	if len(w.prices) >= priceAggLimit {
		w.priceTruncated = true
		return
	}
	w.prices[key] = &priceAgg{
		model: l.ModelName, group: l.Group, mode: r.mode, tier: r.tier, modelRatio: r.modelRatio,
		perCallPrice: r.perCallPrice, groupRatio: r.groupRatio, groupRatioKind: r.groupRatioKind, detail: r.priceDetail, count: 1,
	}
	w.priceOrder = append(w.priceOrder, key)
}

// finish 收尾明细表、写入充值明细 / 对账汇总 / 价格说明并关闭 ZIP，返回 ZIP 的字节。只能调用一次。
func (w *userLogsExportWriter) finish(truncated bool, recharges []model.RechargeExportRow, rechargeTruncated bool) ([]byte, error) {
	w.detail.Flush()
	if err := w.detail.Error(); err != nil {
		return nil, err
	}
	rechargeRows, totals := w.rechargeRows(recharges, rechargeTruncated)
	if err := writeCSVEntry(w.zw, "充值明细.csv", rechargeRows); err != nil {
		return nil, err
	}
	if err := writeCSVEntry(w.zw, "对账汇总.csv", w.reconcileRows(truncated, totals, rechargeTruncated)); err != nil {
		return nil, err
	}
	if err := writeCSVEntry(w.zw, "价格说明.csv", w.priceRows()); err != nil {
		return nil, err
	}
	if err := w.zw.Close(); err != nil {
		return nil, err
	}
	return w.buf.Bytes(), nil
}

// rechargeTotals 是对账用的充值合计。
type rechargeTotals struct {
	recharge, adjust int // 充值（正数入账）合计、其它额度调整（扣减 / 覆盖 / 退款工单）净额
	unknown          int // 金额无法从日志读出的条数
	nonBalance       int // 不进入余额的记录条数（邀请返利）
}

var rechargeIncomeKinds = map[string]bool{
	model.RechargeKindPayment:     true,
	model.RechargeKindRedemption:  true,
	model.RechargeKindAdminAdd:    true,
	model.RechargeKindRegister:    true,
	model.RechargeKindInvitee:     true,
	model.RechargeKindCheckin:     true,
	model.RechargeKindAffTransfer: true,
}

func (w *userLogsExportWriter) rechargeRows(recharges []model.RechargeExportRow, truncated bool) ([][]string, rechargeTotals) {
	rows := [][]string{w.withUser([]string{"时间", "类型"}, []string{"用户ID", "用户名"},
		[]string{"金额(元)", "额度", "实付金额", "支付方式", "订单号或兑换码", "是否计入余额", "说明"})}
	var totals rechargeTotals
	for _, r := range recharges {
		amount, quota, paid := "", "", ""
		if r.QuotaKnown {
			amount = strconv.FormatFloat(r.Amount, 'f', 6, 64)
			quota = strconv.Itoa(r.Quota)
		}
		if r.Kind == model.RechargeKindPayment {
			paid = strconv.FormatFloat(r.PaidMoney, 'f', 2, 64)
		}
		into := "是"
		if !r.IntoBalance {
			into = "否"
			totals.nonBalance++
		}
		switch {
		case !r.QuotaKnown:
			totals.unknown++
		case !r.IntoBalance:
		case rechargeIncomeKinds[r.Kind] && r.Quota > 0:
			totals.recharge += r.Quota
		default:
			totals.adjust += r.Quota
		}
		rows = append(rows, w.withUser(
			[]string{time.Unix(r.CreatedAt, 0).Format("2006-01-02 15:04:05"), r.Kind},
			[]string{strconv.Itoa(r.UserId), csvSafeText(r.Username)},
			[]string{amount, quota, paid, csvSafeText(r.PaymentMethod), csvSafeText(r.Reference), into, csvSafeText(r.Note)},
		))
	}
	if truncated {
		rows = append(rows, []string{fmt.Sprintf("注：充值明细已达单次上限 %d 条，仅含时间最早的部分，请缩小时间范围分批导出", len(recharges))})
	}
	return rows, totals
}

func (w *userLogsExportWriter) reconcileRows(truncated bool, totals rechargeTotals, rechargeTruncated bool) [][]string {
	rows := [][]string{{
		"模型", "调用次数", "输入Tokens合计", "输出Tokens合计", "缓存读取Tokens合计", "缓存写入Tokens合计",
		"消费金额(元)合计", "已返还(元)合计", "净消费(元)合计", "复算一致条数", "需复核条数",
	}}
	aggRow := func(name string, a *userLogsExportAgg, count int) []string {
		return []string{
			name, strconv.Itoa(count), strconv.Itoa(a.prompt), strconv.Itoa(a.completion),
			strconv.FormatInt(a.cacheRead, 10), strconv.FormatInt(a.cacheWrite, 10),
			quotaToYuan(a.quota), quotaToYuan(a.refunded), quotaToYuan(a.quota - a.refunded),
			strconv.Itoa(a.consistent), strconv.Itoa(a.needReview),
		}
	}
	totalCount := 0
	for _, k := range w.order {
		a := w.summary[k]
		rows = append(rows, aggRow(csvSafeText(k), a, a.count))
		totalCount += a.count
	}
	rows = append(rows, aggRow("总计", &w.total, totalCount))
	rows = append(rows, []string{})

	net := totals.recharge + totals.adjust + w.refundQuota - w.consumeQuota
	rows = append(rows,
		[]string{"对账项目", "金额(元)", "额度", "说明"},
		[]string{"期间充值合计", quotaToYuan(totals.recharge), strconv.Itoa(totals.recharge), "充值明细中计入余额的支付订单、兑换码、管理员增加额度、签到、注册与邀请码赠送、邀请额度划转到余额"},
		[]string{"期间其它额度调整", quotaToYuan(totals.adjust), strconv.Itoa(totals.adjust), "管理员扣减或覆盖额度、退款工单的扣减与退还（扣减为负）"},
		[]string{"期间消费合计", quotaToYuan(w.consumeQuota), strconv.Itoa(w.consumeQuota), "使用明细中类型为「消费」的记录"},
		[]string{"期间返还合计", quotaToYuan(w.refundQuota), strconv.Itoa(w.refundQuota), "使用明细中类型为「退款」的记录（消费返还、任务失败退回、结算退差额）；明细「已返还额度」列标的是被返还的原消费，金额已包含在这里，不要重复相加"},
		[]string{"期间净变化", quotaToYuan(net), strconv.Itoa(net), "充值合计 + 其它额度调整 + 返还合计 - 消费合计"},
		[]string{"期初、期末余额", "", "", "不提供：只按本期记录对账，不推算余额"},
	)
	var notes []string
	if totals.unknown > 0 {
		notes = append(notes, fmt.Sprintf("充值明细中有 %d 条记录无法从日志读出金额，未计入合计", totals.unknown))
	}
	if totals.nonBalance > 0 {
		notes = append(notes, fmt.Sprintf("充值明细中有 %d 条邀请返利计入邀请额度、不直接进入余额，未计入合计；划转到余额时另有「邀请额度划转到余额」记录计入充值合计（2026-12 之前的划转没有日志，无法列出）", totals.nonBalance))
	}
	f := w.filter
	if f.LogType != model.LogTypeUnknown || f.ModelName != "" || f.TokenName != "" || f.Group != "" || f.RequestId != "" || f.UpstreamRequestId != "" || f.ChannelId > 0 {
		notes = append(notes, "本次导出带有类型 / 模型 / Token / 分组等筛选：消费与返还只含符合筛选的记录，充值明细只按时间（及用户）筛选，净变化不代表账户整体变化")
	}
	if truncated {
		notes = append(notes, fmt.Sprintf("注：导出已达单次上限 %d 条，仅含时间最早的部分，请缩小时间范围分批导出", w.total.count))
	}
	if rechargeTruncated {
		notes = append(notes, "充值明细已达单次上限，合计只含已列出的部分")
	}
	notes = append(notes, "金额单位为元（站内 1 元 = 1 美元），额度 = 金额 × "+strconv.FormatFloat(common.GetQuotaPerUnit(), 'f', -1, 64))
	for _, n := range notes {
		rows = append(rows, []string{"说明", "", "", n})
	}
	return rows
}

// billingModeExplanations 是价格说明里各计费方式与名词的中文说明。
var billingModeExplanations = [][]string{
	{"按量（倍率）", "金额 = Σ(各项 tokens × 单价) × 分组倍率。输入单价（元/百万tokens）= 模型倍率 × 1000000 ÷ 每元额度；输出、缓存读写、图片等单价 = 输入单价 × 各自的倍率（补全倍率、缓存倍率等）"},
	{"按次", "金额 = 按次单价 × 分组倍率 × 参数倍率（如生成张数）"},
	{"表达式/阶梯", "按管理员配置的计费表达式计价：根据输入长度等条件匹配档位（匹配档位列），金额 = Σ(各项 tokens × 该档单价) × 分时或请求规则倍率 × 分组倍率"},
	{"固定单价", "表达式只有一个档位的固定 token 单价，计算方式同表达式"},
	{"按音频秒数", "语音识别按音频秒数计费，Tokens 列即秒数"},
	{"按时长", "视频等任务按时长计费：每秒单价 × 秒数 × 分组倍率"},
	{"任务", "异步任务提交时按价格规则算出基础费用（已含分组倍率），再乘任务参数倍率（时长、分辨率等）"},
	{"任务结算", "任务完成后按实际结果结算：实际额度 - 提交时预扣额度 = 差额，正数补扣（类型为消费），负数退回（类型为退款）"},
	{"退款", "返还到余额的额度"},
	{"违规扣费", "上游判定违规时按固定金额 × 分组倍率扣费"},
	{"批量文件", "批量文件任务提交时的预扣额度"},
	{"输入Tokens 调整", "部分接口的输入 Tokens 已包含缓存、图片、音频，单独计价的部分会先从输入里扣除（计费过程第一步列出）；Claude 接口的缓存未单独计价时并入输入"},
	{"缓存读取 / 缓存写入", "命中提示词缓存的部分按缓存读取单价计费；写入缓存按缓存写入单价，Claude 区分 5 分钟与 1 小时，OpenAI 区分 30 分钟与 12 小时"},
	{"分组倍率 / 用户专属倍率", "按令牌分组的倍率；管理员为你单独设置的倍率显示为用户专属倍率"},
	{"复算一致", "按公式复算金额 × 每元额度四舍五入后，与实际扣费相差不超过 1 额度即视为一致"},
	{"计费明细来源", "结算记录：扣费时由计费代码直接写入；旧日志重建：早期日志没有结算明细，按日志字段重建，可能缺少附加费用"},
	{"会话指纹", "同一会话（如 prompt_cache_key、会话 ID）取值的 SHA1 前 8 位，可用来把同一会话的请求归在一起，不含原值"},
	{"管理员调整金额", "以 ¥ 记录的管理员调整按导出时的汇率换算，历史汇率改动过时可能有偏差。"},
}

func (w *userLogsExportWriter) priceRows() [][]string {
	rows := [][]string{{"模型", "分组", "计费方式", "匹配档位", "模型倍率", "按次单价(元)", "分组倍率", "倍率说明", "单价明细", "出现次数"}}
	for _, k := range w.priceOrder {
		p := w.prices[k]
		rows = append(rows, []string{
			csvSafeText(p.model), csvSafeText(p.group), p.mode, csvSafeText(p.tier), p.modelRatio, p.perCallPrice,
			p.groupRatio, p.groupRatioKind, csvSafeText(p.detail), strconv.Itoa(p.count),
		})
	}
	if w.priceTruncated {
		rows = append(rows, []string{fmt.Sprintf("注：价格组合超过 %d 种，其余未列出", priceAggLimit)})
	}
	rows = append(rows, []string{}, []string{"名词", "说明"})
	rows = append(rows, billingModeExplanations...)
	return rows
}
