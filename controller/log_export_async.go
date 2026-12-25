package controller

// eflow: 普通用户「离线导出」使用日志（报账用）。
// 同步导出（ExportUserLogs）一次取最多 10w 行、内存拼 ZIP 再回传，大区间会长时间
// 占着一个 in-flight 请求，吃限流额度还容易在 CF ~100s 边界超时。离线导出改为：
//   1) 立即入队、立刻返回（「任务已提交，完成后发到邮箱」）；
//   2) 后台 goroutine 跑查询（放宽到 30w 行 / 120s）→ 拼 ZIP → 存到共享卷
//      （service.SaveLogExportFile，24 小时后清理）→ 发邮件，邮件里只有下载链接，不带附件，
//      所以文件多大都能发；链接指向控制台 /export-download/<id>，登录发起导出的账号后下载
//      （GET /api/log/export/download/:id，见 log_export_download.go）。
// 邮件按发起人的语言渲染（i18n/locales/*.yaml 的 email.log_export.*）。

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"eflow.local/new-api/common"
	"eflow.local/new-api/i18n"
	"eflow.local/new-api/model"
	"eflow.local/new-api/service"
	"eflow.local/new-api/setting/system_setting"

	gopool "eflow.local/new-api/internal/drainpool"
	"github.com/gin-gonic/gin"
)

const (
	// offlineExportRowLimit 离线导出单次最大行数（后台跑，比同步的 10w 放宽）。
	offlineExportRowLimit = 300000
	// offlineExportQueryTimeout 离线导出查询超时（后台跑，可比同步的 30s 放宽）。
	offlineExportQueryTimeout = 120 * time.Second
	// offlineExportGlobalConcurrency 全局同时在跑的离线导出任务数上限，保护机器内存。
	offlineExportGlobalConcurrency = 2
)

// 测试替换点：发信与当前时间。
var (
	sendOfflineExportEmail = common.SendEmail
	offlineExportNow       = time.Now
)

// offlineExportJobs 跟踪「每用户当前是否有离线导出在跑」。任务在后台 goroutine
// 全程持有（不是 HTTP 请求生命周期——UserConcurrencyLimit 在 handler return 即
// 释放，对异步任务无效，故这里自管）。
var (
	offlineExportMu   sync.Mutex
	offlineExportJobs = make(map[int]struct{})
	// offlineExportSlots 全局并发信号量。
	offlineExportSlots = make(chan struct{}, offlineExportGlobalConcurrency)
)

// tryAcquireOfflineExport 尝试为某用户占一个离线导出名额。返回是否成功、以及失败原因。
// 成功时同时占用「用户单任务」和「全局并发」两把锁，必须在任务结束时
// releaseOfflineExport 释放。
func tryAcquireOfflineExport(userId int) (ok bool, reason *common.Message) {
	offlineExportMu.Lock()
	if _, exists := offlineExportJobs[userId]; exists {
		offlineExportMu.Unlock()
		return false, common.NewMessage("You already have an offline export in progress. Try again after it finishes")
	}
	// 先尝试占全局名额（非阻塞），占不到说明系统繁忙。
	select {
	case offlineExportSlots <- struct{}{}:
	default:
		offlineExportMu.Unlock()
		return false, common.NewMessage("The export service is busy. Please try again later")
	}
	offlineExportJobs[userId] = struct{}{}
	offlineExportMu.Unlock()
	return true, nil
}

// releaseOfflineExport 释放某用户的离线导出名额（用户单任务 + 全局并发）。
func releaseOfflineExport(userId int) {
	offlineExportMu.Lock()
	delete(offlineExportJobs, userId)
	offlineExportMu.Unlock()
	select {
	case <-offlineExportSlots:
	default:
	}
}

// ExportUserLogsAsync 处理离线导出请求：解析收件邮箱、占名额、起后台任务、立刻返回。
func ExportUserLogsAsync(c *gin.Context) {
	startOfflineExport(c, userLogExportFilterFromQuery(c))
}

// ExportLogsForUserAsync 超级管理员离线导出（指定用户或全部用户，可按渠道筛）。邮件默认发到
// 发起人自己的绑定邮箱（不是被导出用户的邮箱）；任务名额按发起的管理员计。
func ExportLogsForUserAsync(c *gin.Context) {
	filter, ok := adminLogExportFilterFromQuery(c)
	if !ok {
		return
	}
	startOfflineExport(c, filter)
}

// resolveOfflineExportRecipient 决定离线导出邮件的收件人，返回收件地址；不允许时返回给用户的提示。
//
// 用户可以填任意收件邮箱（例如财务邮箱），不要求是账号绑定的邮箱；没填就用绑定邮箱。
// 填写的必须是单个地址：SMTP 发送按 ; 拆收件人，带引号的本地部分也能拆出多个收件人，
// 不校验的话一个参数就能群发。
func resolveOfflineExportRecipient(requested, bound string) (recipient string, message *common.Message) {
	requested = strings.TrimSpace(requested)
	bound = strings.TrimSpace(bound)
	if requested == "" {
		if bound == "" {
			return "", common.NewMessage("You have not bound an email address. Bind one in personal settings or enter a recipient email here")
		}
		return bound, nil
	}
	if common.Validate.Var(requested, "required,email") != nil || !isSingleNotificationEmail(requested) {
		return "", common.NewMessage("Invalid recipient email. Enter a single email address and try again")
	}
	return requested, nil
}

// startOfflineExport 解析收件邮箱（发起人的）、为发起人占名额并起后台任务。
func startOfflineExport(c *gin.Context, filter model.UserLogExportFilter) {
	requesterId := c.GetInt("id")

	// 收件人：填了就用填写的单个地址，没填用发起人的绑定邮箱。见 resolveOfflineExportRecipient。
	bound, err := model.GetUserEmail(requesterId)
	if err != nil {
		bound = ""
	}
	recipient, message := resolveOfflineExportRecipient(c.Query("email"), bound)
	if message != nil {
		common.ApiError(c, message)
		return
	}

	// 占名额（发起人单任务 + 全局并发），占不到直接拒绝。
	if ok, reason := tryAcquireOfflineExport(requesterId); !ok {
		common.ApiError(c, reason)
		return
	}

	// 快照本次筛选参数，交给后台 goroutine（c 不能跨协程用）。
	job := offlineExportParams{
		recipient:   recipient,
		filter:      filter,
		requesterId: requesterId,
		lang:        i18n.StatedLang(c),
		linkBase:    offlineExportLinkBase(c),
	}

	gopool.Go(func() {
		defer releaseOfflineExport(requesterId)
		runOfflineExport(job)
	})

	common.ApiSuccessT(c, "Offline export submitted. It will be sent to {{email}} when finished; check your inbox later", nil,
		map[string]any{"email": common.MaskEmail(recipient)})
}

type offlineExportParams struct {
	recipient string
	filter    model.UserLogExportFilter
	// requesterId 是发起导出的账号，下载链接只给它用（管理员替别人导出时归管理员）。
	requesterId int
	// lang 是发起人的语言（邮件按它渲染），linkBase 是下载页地址的站点前缀。
	lang     string
	linkBase string
}

// offlineExportLinkBase 返回下载链接的站点前缀：优先系统设置的服务器地址，没设置时用本次请求的地址。
func offlineExportLinkBase(c *gin.Context) string {
	if addr := strings.TrimRight(strings.TrimSpace(system_setting.GetServerAddress()), "/"); addr != "" {
		return addr
	}
	if c == nil || c.Request == nil {
		return ""
	}
	scheme := "http"
	if c.Request.TLS != nil {
		scheme = "https"
	}
	if proto, _, _ := strings.Cut(c.GetHeader("X-Forwarded-Proto"), ","); strings.TrimSpace(proto) != "" {
		scheme = strings.ToLower(strings.TrimSpace(proto))
	}
	return scheme + "://" + c.Request.Host
}

// offlineUserLogExportOptions 返回离线导出的口径：30w 行 / 120s（所有批次合计）。
func offlineUserLogExportOptions() model.UserLogExportOptions {
	return model.UserLogExportOptions{RowLimit: offlineExportRowLimit, QueryTimeout: offlineExportQueryTimeout}
}

// runOfflineExport 在后台执行查询 + 拼 ZIP + 存文件 + 发下载链接邮件。所有错误只记日志
// （用户侧已提示「稍后查收」），不阻塞、不抛给请求方。
func runOfflineExport(p offlineExportParams) {
	nameParams := map[string]any{"SystemName": common.GetBrandingSettings().SystemName}
	fail := func(key string) {
		_ = sendOfflineExportEmail(i18n.Translate(p.lang, i18n.MsgEmailLogExportFailedSubject, nameParams), p.recipient,
			"<p>"+i18n.Translate(p.lang, key)+"</p>")
	}
	export, err := buildUserLogsExport(p.filter, offlineUserLogExportOptions())
	if err != nil {
		var packErr *userLogsExportPackError
		if errors.As(err, &packErr) {
			common.SysError(fmt.Sprintf("offline export: build zip failed for user %d: %s", p.filter.UserId, err.Error()))
			fail(i18n.MsgEmailLogExportFailedPack)
			return
		}
		common.SysError(fmt.Sprintf("offline export: query failed for user %d: %s", p.filter.UserId, err.Error()))
		fail(i18n.MsgEmailLogExportFailedQuery)
		return
	}

	meta, err := service.SaveLogExportFile(p.requesterId, exportFilename(p.filter), export.zip, offlineExportNow())
	if err != nil {
		common.SysError(fmt.Sprintf("offline export: save file failed for user %d: %s", p.filter.UserId, err.Error()))
		fail(i18n.MsgEmailLogExportFailedPack)
		return
	}

	link := p.linkBase + "/export-download/" + meta.ID
	body := "<p>" + i18n.Translate(p.lang, i18n.MsgEmailLogExportReady, map[string]any{
		"Range": exportRangeText(p.lang, p.filter.StartTimestamp, p.filter.EndTimestamp),
		"Rows":  export.rows,
	}) + "</p>"
	body += "<p>" + i18n.Translate(p.lang, i18n.MsgEmailLogExportDownload, map[string]any{
		"Hours": int(service.LogExportFileTTL().Hours()),
		"Link":  link,
	}) + "</p>"
	body += "<p>" + i18n.Translate(p.lang, i18n.MsgEmailLogExportContents) + "</p>"
	if export.truncated {
		body += "<p>" + i18n.Translate(p.lang, i18n.MsgEmailLogExportTruncated, map[string]any{"Limit": offlineExportRowLimit}) + "</p>"
	}
	body += "<p>—— " + common.GetBrandingSettings().SystemName + "</p>"
	if err := sendOfflineExportEmail(i18n.Translate(p.lang, i18n.MsgEmailLogExportSubject, nameParams), p.recipient, body); err != nil {
		common.SysError(fmt.Sprintf("offline export: send mail failed for user %d: %s", p.filter.UserId, err.Error()))
	}
}

// exportRangeText 把导出时间区间渲染成可读文本，用于邮件正文。
func exportRangeText(lang string, startTimestamp, endTimestamp int64) string {
	if startTimestamp != 0 && endTimestamp != 0 {
		return time.Unix(startTimestamp, 0).Format("2006-01-02") + " – " + time.Unix(endTimestamp, 0).Format("2006-01-02")
	}
	return i18n.Translate(lang, i18n.MsgEmailLogExportRangeAll)
}
