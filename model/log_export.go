package model

// eflow: 用户使用日志导出（报账明细）。复用 GetUserLogs 的 WHERE 过滤，
// 但不分页、按时间升序，便于财务直接贴报销单。带硬行数上限保护 4C8G 机器。
//
// 读取方式：只查导出用到的列，按 (created_at, id) 游标分批读，每批交给调用方写出后
// 即可回收，内存占用与导出行数无关。日志表是审计数据，这里只读不写。

import (
	"context"
	"database/sql"
	"time"

	"eflow.local/new-api/common"

	"gorm.io/gorm"
)

// logExportRowLimit 同步导出（直接下载）单次最大行数，超出截断（取最早的部分）。
const logExportRowLimit = 100000

// logExportQueryTimeout 同步导出的查询超时，所有批次合计。
const logExportQueryTimeout = 30 * time.Second

// logExportRowLimitOffline 离线导出（后台异步发邮件）单次最大行数。
// 后台跑、不占 HTTP 请求与限流额度，可比同步导出放宽。
const logExportRowLimitOffline = 300000

// logExportRefundChunk 是导出补"已返还"标记时每批查询凭证的日志 ID 数，
// 避免拼出超过占位符上限的 IN 列表。
const logExportRefundChunk = 1000

// logExportBatchSize 是导出每批交给调用方的行数。同一时刻内存里不超过两批。
const logExportBatchSize = 5000

// logExportWindowSeconds 是不限用户导出时每个时间窗的默认长度。线上每小时约几千条日志，
// 一个窗口的范围扫描和排序都很小。
const logExportWindowSeconds = 3600

// LogExportAllUsersNeedsRange 是不限用户导出缺少时间段时的提示（控制台消息 key，英文原文）。
const LogExportAllUsersNeedsRange = "Select a start and end time to export all users"

// errLogExportFailed 是导出查询失败时给控制台的提示，详细错误只写服务器日志。
var errLogExportFailed = common.NewMessage("Failed to export logs")

// logExportColumns 是导出读取的全部列：明细表输出的标量列、补"已返还"标记和游标用到的
// id / user_id，以及解析计费明细用的 other（billing_breakdown、缓存 token、倍率等，
// 写出时只取白名单字段，见 controller/log_export.go）。content 大文本列导出用不到，不读。
var logExportColumns = []string{
	"logs.id",
	"logs.user_id",
	"logs.created_at",
	"logs.type",
	"logs.model_name",
	"logs." + logGroupCol,
	"logs.token_name",
	"logs.prompt_tokens",
	"logs.completion_tokens",
	"logs.use_time",
	"logs.is_stream",
	"logs.quota",
	"logs.request_id",
	"logs.upstream_request_id",
	"logs.billing_anomaly",
	"logs.other",
}

// logExportAdminColumns 是超级管理员导出额外读取的列：不限用户导出时明细多出用户名。
var logExportAdminColumns = []string{
	"logs.username",
}

// UserLogExportFilter 是导出的筛选条件，字段与 GetUserLogs 列表筛选一一对应。
type UserLogExportFilter struct {
	UserId            int
	LogType           int
	StartTimestamp    int64
	EndTimestamp      int64
	ModelName         string
	TokenName         string
	Group             string
	RequestId         string
	UpstreamRequestId string
	// Admin 标记超级管理员导出：UserId 为 0 时导出全部用户，可按 ChannelId 筛渠道，
	// 另外读出用户名（不限用户导出时用来区分行）。用户自助导出必须为 false，此时 ChannelId 被忽略。
	Admin     bool
	ChannelId int
}

// UserLogExportOptions 控制一次导出的规模。
type UserLogExportOptions struct {
	// RowLimit 最大导出行数，超出截断（取最早的部分）。
	RowLimit int
	// QueryTimeout 是整次导出的总超时：所有批次的查询共用这一个期限，不是每批各算各的。
	QueryTimeout time.Duration
	// BatchSize 每批读取的行数，不大于 0 时用 logExportBatchSize。
	BatchSize int
	// WindowSeconds 不限用户导出时每个时间窗的秒数，不大于 0 时用 logExportWindowSeconds。
	WindowSeconds int64
}

// SyncUserLogExportOptions 返回同步导出（直接下载）的口径：10w 行 / 30s。
func SyncUserLogExportOptions() UserLogExportOptions {
	return UserLogExportOptions{RowLimit: logExportRowLimit, QueryTimeout: logExportQueryTimeout}
}

// logExportIndex 选出驱动导出查询的索引。导出按 (created_at, id) 升序读，强制走一个以等值列开头、
// 后接 (created_at, id) 的索引：每批都是索引上一段连续的有序范围，不排序、不做 index_merge，
// 取够一批就停，整次导出只把命中的行扫一遍。不强制时 MySQL 会按统计选单列索引（如按渠道选
// channel_id 单列索引后每批把该渠道全部历史读一遍再 filesort；按模型筛时做 index_merge 再排序）。
//
// 优先级：用户 > 渠道（仅管理员）> 分组；三者都没有时返回 windowed=true，按时间窗分段读
// (created_at, type) 索引——一个窗口只是一小段范围，排序量有上限。
func logExportIndex(f UserLogExportFilter) (index string, windowed bool) {
	switch {
	case f.UserId > 0:
		return "idx_logs_user_created_id", false
	case f.Admin && f.ChannelId > 0:
		return "idx_logs_channel_created_id", false
	case f.Group != "":
		return "idx_logs_group_created_id", false
	default:
		return "idx_created_at_type", true
	}
}

// ForEachUserLogExportBatch 按 created_at、id 升序把某用户在筛选条件下的日志分批交给 handle，
// 返回值标记是否触达行数上限被截断。各批首尾相接，合起来与一次性按同样排序取回的结果
// 完全一致，没有匹配行时 handle 一次也不会被调用。
//
// handle 拿到的日志只填了 logExportColumns 里的列和"已返还"标记；
// 这批日志在 handle 返回后不再被引用。handle 返回的错误会原样返回并终止读取；
// 查询失败（含超时）记系统日志并返回统一的"导出日志失败"。
func ForEachUserLogExportBatch(f UserLogExportFilter, opts UserLogExportOptions, handle func(logs []*Log) error) (truncated bool, err error) {
	batchSize := opts.BatchSize
	if batchSize <= 0 {
		batchSize = logExportBatchSize
	}
	// 用户自助导出没有用户 ID 时直接拒绝，不能退化成导出全部用户。
	if !f.Admin && f.UserId <= 0 {
		return false, errLogExportFailed
	}

	// eflow: 给一个比 logQueryTimeout 长、但有界的超时，覆盖全部批次；ctx 取消会中断正在跑的查询。
	ctx, cancel := context.WithTimeout(context.Background(), opts.QueryTimeout)
	defer cancel()

	// 所有批次在同一个只读事务的一致性快照里读：导出期间新写入的日志不会插进已经读过的
	// 游标之前或之后，结果与一条语句一次取回的相同。事务只读，结束时一律回滚。
	snapshot := LOG_DB.WithContext(ctx).Begin(&sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if snapshot.Error != nil {
		common.SysError("failed to export user logs: " + snapshot.Error.Error())
		return false, errLogExportFailed
	}
	defer snapshot.Rollback()

	index, windowed := logExportIndex(f)
	tx := snapshot.Table("logs FORCE INDEX (`" + index + "`)")
	if f.UserId > 0 {
		tx = tx.Where("logs.user_id = ?", f.UserId)
	}
	if f.LogType != LogTypeUnknown {
		tx = tx.Where("logs.type = ?", f.LogType)
	}
	columns := logExportColumns
	if f.Admin {
		if f.ChannelId > 0 {
			tx = tx.Where("logs.channel_id = ?", f.ChannelId)
		}
		columns = append(append([]string{}, logExportColumns...), logExportAdminColumns...)
	}

	// 与列表同一套 model/token 过滤，保证"看到的"就是"导出的"。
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
	// Session 让每批都从这份筛选条件的副本出发，游标条件不会逐批累加。
	base := tx.Select(columns).Order("logs.created_at asc, logs.id asc").Session(&gorm.Session{})

	// 没有用户、渠道、分组可以定位时（只有管理员能这样导），按时间窗分段读，见 logExportIndex。
	windowSeconds := opts.WindowSeconds
	if windowSeconds <= 0 {
		windowSeconds = logExportWindowSeconds
	}
	var windowLo, windowHi int64
	if windowed {
		if f.StartTimestamp <= 0 || f.EndTimestamp < f.StartTimestamp {
			return false, common.NewMessage(LogExportAllUsersNeedsRange)
		}
		windowLo = f.StartTimestamp
		windowHi = min(windowLo+windowSeconds-1, f.EndTimestamp)
	}

	var (
		emitted       int
		pending       []*Log
		hasCursor     bool
		lastCreatedAt int64
		lastID        int
	)
	// flush 把攒下的行补上"已返还"标记后交给 handle。多个窗口的行攒满一批再交，
	// 返还凭证的查询次数只与行数有关，与窗口数无关。
	flush := func() error {
		if len(pending) == 0 {
			return nil
		}
		// 与列表一致带上"已返还"标记；必须在 formatUserLogs 改写日志 ID 之前。
		for start := 0; start < len(pending); start += logExportRefundChunk {
			end := min(start+logExportRefundChunk, len(pending))
			if err := enrichUsageRefundLogs(ctx, pending[start:end]); err != nil {
				common.SysError("failed to mark refunded export logs: " + err.Error())
				return errLogExportFailed
			}
		}
		// eflow: 不再按 /self 的规则投影 other：导出写出时只取白名单字段（用量、本站售价与倍率、
		// 计费明细、会话指纹），用户自助导出与管理员导出输出完全相同，渠道、上游模型、
		// admin_info 其余内容一律不写。
		if err := handle(pending); err != nil {
			return err
		}
		emitted += len(pending)
		pending = nil
		return nil
	}

	for {
		// 多取一行用来判断是否超过上限，总共最多读 RowLimit+1 行。
		read := emitted + len(pending)
		limit := min(batchSize, opts.RowLimit-read+1)
		query := base
		if windowed {
			query = query.Where("logs.created_at >= ? AND logs.created_at <= ?", windowLo, windowHi)
		}
		if hasCursor {
			// 等价于 (created_at, id) > (lastCreatedAt, lastID)；写成范围条件加过滤，
			// 让索引从游标处继续往后扫，而不是用越来越大的 OFFSET。
			query = query.Where("logs.created_at >= ? AND (logs.created_at > ? OR logs.id > ?)", lastCreatedAt, lastCreatedAt, lastID)
		}
		batch := make([]*Log, 0, limit)
		if err = query.Limit(limit).Find(&batch).Error; err != nil {
			common.SysError("failed to export user logs: " + err.Error())
			return false, errLogExportFailed
		}
		fetched := len(batch)
		if read+fetched > opts.RowLimit {
			batch = batch[:opts.RowLimit-read]
			truncated = true
		}
		if len(batch) > 0 {
			last := batch[len(batch)-1]
			hasCursor, lastCreatedAt, lastID = true, last.CreatedAt, last.Id
			pending = append(pending, batch...)
		}

		done := truncated || (fetched < limit && (!windowed || windowHi >= f.EndTimestamp))
		if done || len(pending) >= batchSize {
			if err = flush(); err != nil {
				return false, err
			}
		}
		if done {
			return truncated, nil
		}
		if fetched < limit {
			// 当前窗口读完，换下一个窗口；游标条件跨窗口依然成立。
			windowLo = windowHi + 1
			windowHi = min(windowLo+windowSeconds-1, f.EndTimestamp)
		}
	}
}
