package model

// eflow: 使用日志导出里的「充值明细」：导出期间内的额度增加 / 扣减记录。只读，不改任何数据。
//
// 来源（时间范围与导出筛选一致；模型、Token、分组、渠道等筛选不适用于充值）：
//   - 支付订单：top_ups 里 status=success 的订单，按完成时间（缺失时按创建时间）落在区间内。
//     amount 单位是元（站内 1 元 = 1 美元），到账额度 = amount × QuotaPerUnit（与入账代码一致）。
//   - 兑换码：logs 里的兑换日志（type=1，「通过兑换码充值 …，兑换码ID N」），额度与兑换码取自 redemptions，
//     兑换码只保留后 4 位。在线支付成功也会写 type=1 日志，与 top_ups 重复，不再列出。
//   - 管理员加减 / 覆盖额度、工单退款的扣减与退还（type=3）；注册赠送、邀请码赠送、签到、
//     邀请返利（计入邀请额度）、邀请额度划转到余额、提交退款申请扣减（type=4）。这些日志的 quota 列为 0，金额只写在文本里，
//     这里按写入时的格式解析；解析不出金额的照样列出、金额留空。
//
// 读取 logs 时只用现有索引：指定用户走 idx_logs_user_created_id，不限用户按天分段走 idx_created_at_type。

import (
	"context"
	"database/sql"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"eflow.local/new-api/common"
	"eflow.local/new-api/setting/operation_setting"

	"github.com/shopspring/decimal"
)

// rechargeExportRowLimit 充值明细单次最多输出的行数，超出截断（取最早的部分）。
const rechargeExportRowLimit = 20000

// rechargeExportWindowSeconds 不限用户时按天分段读取 logs。
const rechargeExportWindowSeconds = 86400

// 充值明细的类型。
const (
	RechargeKindPayment      = "支付订单"
	RechargeKindRedemption   = "兑换码"
	RechargeKindAdminAdd     = "管理员增加额度"
	RechargeKindAdminSub     = "管理员扣减额度"
	RechargeKindAdminSet     = "管理员覆盖额度"
	RechargeKindRefundApply  = "退款申请扣减"
	RechargeKindRefundReturn = "退款审核退还"
	RechargeKindRefundCharge = "退款审核追加扣减"
	RechargeKindRegister     = "注册赠送"
	RechargeKindInvitee      = "邀请码赠送"
	RechargeKindInviter      = "邀请返利（计入邀请额度）"
	RechargeKindAffTransfer  = "邀请额度划转到余额"
	RechargeKindCheckin      = "签到"
)

// RechargeExportRow 是充值明细的一行。Quota 带符号（扣减为负）。
type RechargeExportRow struct {
	CreatedAt     int64
	UserId        int
	Username      string
	Kind          string
	Quota         int
	QuotaKnown    bool
	Amount        float64 // 金额（元）；支付订单为订单 amount，其余为 Quota / QuotaPerUnit
	PaidMoney     float64 // 支付订单的实付金额
	PaymentMethod string
	Reference     string // 订单号、兑换码（脱敏）或工单号
	Note          string
	// IntoBalance 为 false 表示不进入钱包余额（如邀请返利先计入邀请额度），不计入充值合计。
	IntoBalance bool
	sortKey     int64
}

var (
	logQuotaTextRe   = regexp.MustCompile(`([＄$¥¤]?)(-?\d+(?:\.\d+)?)\s*(点额度|额度)`)
	redemptionIdRe   = regexp.MustCompile(`兑换码ID\s*(\d+)`)
	ticketNumberRe   = regexp.MustCompile(`工单 #(\d+)`)
	errRechargeQuery = common.NewMessage("Failed to export top-up details")
)

// parseLogQuotas 解析 logger.LogQuota 写进日志文本的额度（按出现顺序）。
// ＄ 与 1:1 的站内元按 QuotaPerUnit 换算；¥ 按当前 USDExchangeRate 换算回美元；「N 点额度」直接是额度。
func parseLogQuotas(text string) []int {
	qpu := common.GetQuotaPerUnit()
	var out []int
	for _, m := range logQuotaTextRe.FindAllStringSubmatch(text, -1) {
		v, err := strconv.ParseFloat(m[2], 64)
		if err != nil {
			continue
		}
		if m[3] == "点额度" {
			out = append(out, int(v))
			continue
		}
		switch m[1] {
		case "¥":
			rate := operation_setting.GetEpayConfig().USDExchangeRate
			if rate <= 0 {
				continue
			}
			v /= rate
		case "¤":
			rate := operation_setting.GetGeneralSetting().CustomCurrencyExchangeRate
			if rate <= 0 {
				rate = 1
			}
			v /= rate
		}
		out = append(out, int(math.Round(v*qpu)))
	}
	return out
}

// maskRedemptionKey 只保留兑换码后 4 位。
func maskRedemptionKey(key string) string {
	key = strings.TrimSpace(key)
	if len(key) <= 4 {
		return "****"
	}
	return "****" + key[len(key)-4:]
}

// classifyRechargeLog 把一条 type=1/3/4 日志解析成充值明细；与额度无关的日志返回 ok=false。
func classifyRechargeLog(l *Log) (row RechargeExportRow, redemptionID int, ok bool) {
	row = RechargeExportRow{CreatedAt: l.CreatedAt, UserId: l.UserId, Username: l.Username, IntoBalance: true, sortKey: int64(l.Id)}
	content := l.Content
	quotas := parseLogQuotas(content)
	first := func(sign int) {
		if len(quotas) > 0 {
			row.Quota, row.QuotaKnown = sign*quotas[0], true
		}
	}
	if m := ticketNumberRe.FindStringSubmatch(content); m != nil {
		row.Reference = "工单 #" + m[1]
	}
	switch l.Type {
	case LogTypeTopup:
		m := redemptionIdRe.FindStringSubmatch(content)
		if m == nil {
			return row, 0, false // 在线支付日志，与 top_ups 订单重复
		}
		id, _ := strconv.Atoi(m[1])
		row.Kind = RechargeKindRedemption
		first(1)
		return row, id, true
	case LogTypeManage:
		switch {
		case strings.HasPrefix(content, "管理员增加用户额度"):
			row.Kind = RechargeKindAdminAdd
			first(1)
		case strings.HasPrefix(content, "管理员减少用户额度"):
			row.Kind = RechargeKindAdminSub
			first(-1)
		case strings.HasPrefix(content, "管理员覆盖用户额度"):
			row.Kind = RechargeKindAdminSet
			if len(quotas) >= 2 {
				row.Quota, row.QuotaKnown = quotas[1]-quotas[0], true
			}
		case strings.HasPrefix(content, "管理员批准退款并覆盖余额"):
			row.Kind = RechargeKindAdminSet
			if len(quotas) >= 3 {
				row.Quota, row.QuotaKnown = quotas[2]-quotas[1], true
			}
		case strings.HasPrefix(content, "管理员批准退款"):
			switch {
			case strings.Contains(content, "追加扣减"):
				row.Kind = RechargeKindRefundCharge
				if len(quotas) >= 3 {
					row.Quota, row.QuotaKnown = -quotas[2], true
				}
			case strings.Contains(content, "退还"):
				row.Kind = RechargeKindRefundReturn
				if len(quotas) >= 3 {
					row.Quota, row.QuotaKnown = quotas[2], true
				}
			default:
				return row, 0, false // 余额无变动
			}
		case strings.HasPrefix(content, "管理员驳回退款"):
			row.Kind = RechargeKindRefundReturn
			first(1)
		default:
			return row, 0, false
		}
		row.Note = content
		return row, 0, true
	case LogTypeSystem:
		switch {
		case strings.HasPrefix(content, "用户签到"):
			row.Kind = RechargeKindCheckin
		case strings.HasPrefix(content, "新用户注册赠送"):
			row.Kind = RechargeKindRegister
		case strings.HasPrefix(content, "使用邀请码赠送"):
			row.Kind = RechargeKindInvitee
		case strings.HasPrefix(content, "邀请用户赠送"):
			row.Kind = RechargeKindInviter
			row.IntoBalance = false
			row.Note = "计入邀请额度，划转到余额时另记一条「邀请额度划转到余额」（2026-12 之前的划转没有日志）"
		case strings.HasPrefix(content, "邀请额度划转到余额"):
			row.Kind = RechargeKindAffTransfer
		case strings.HasPrefix(content, "提交退款申请"):
			row.Kind = RechargeKindRefundApply
			first(-1)
			row.Note = content
			return row, 0, true
		default:
			return row, 0, false
		}
		first(1)
		if row.Note == "" {
			row.Note = content
		}
		return row, 0, true
	}
	return row, 0, false
}

// ListRechargeExportRows 读出导出区间内的充值明细，按时间升序；truncated 表示超过上限被截断。
func ListRechargeExportRows(f UserLogExportFilter, opts UserLogExportOptions) (rows []RechargeExportRow, truncated bool, err error) {
	if !f.Admin && f.UserId <= 0 {
		return nil, false, errRechargeQuery
	}
	timeout := opts.QueryTimeout
	if timeout <= 0 {
		timeout = logExportQueryTimeout
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	qpu := common.GetQuotaPerUnit()

	// 1) 支付订单。
	var orders []TopUp
	tx := DB.WithContext(ctx).Model(&TopUp{}).Where("status = ?", common.TopUpStatusSuccess)
	if f.UserId > 0 {
		tx = tx.Where("user_id = ?", f.UserId)
	}
	if f.StartTimestamp != 0 {
		tx = tx.Where("(CASE WHEN complete_time > 0 THEN complete_time ELSE create_time END) >= ?", f.StartTimestamp)
	}
	if f.EndTimestamp != 0 {
		tx = tx.Where("(CASE WHEN complete_time > 0 THEN complete_time ELSE create_time END) <= ?", f.EndTimestamp)
	}
	if err = tx.Order("id asc").Limit(rechargeExportRowLimit + 1).Find(&orders).Error; err != nil {
		common.SysError("failed to export top-ups: " + err.Error())
		return nil, false, errRechargeQuery
	}
	usernames := map[int]string{}
	for _, o := range orders {
		at := o.CompleteTime
		if at <= 0 {
			at = o.CreateTime
		}
		quota, qerr := common.QuotaFromDecimalStrict(decimal.NewFromInt(o.Amount).Mul(decimal.NewFromFloat(qpu)))
		row := RechargeExportRow{
			CreatedAt: at, UserId: o.UserId, Kind: RechargeKindPayment,
			Quota: quota, QuotaKnown: qerr == nil, Amount: float64(o.Amount), PaidMoney: o.Money,
			PaymentMethod: o.PaymentMethod, Reference: o.TradeNo, IntoBalance: true, sortKey: int64(o.Id),
		}
		rows = append(rows, row)
		usernames[o.UserId] = ""
	}

	// 2) 日志里的兑换码、管理员调整、赠送、签到、退款申请。
	logRows, redemptionIDs, logTruncated, err := readRechargeLogs(ctx, f)
	if err != nil {
		return nil, false, err
	}
	if len(redemptionIDs) > 0 {
		var codes []Redemption
		ids := make([]int, 0, len(redemptionIDs))
		for _, id := range redemptionIDs {
			ids = append(ids, id)
		}
		if err = DB.WithContext(ctx).Unscoped().Where("id IN ?", ids).Find(&codes).Error; err != nil {
			common.SysError("failed to export redemptions: " + err.Error())
			return nil, false, errRechargeQuery
		}
		byID := make(map[int]Redemption, len(codes))
		for _, c := range codes {
			byID[c.Id] = c
		}
		for i := range logRows {
			id, ok := redemptionIDs[i]
			if !ok {
				continue
			}
			if c, found := byID[id]; found {
				logRows[i].Quota, logRows[i].QuotaKnown = c.Quota, true
				logRows[i].Reference = maskRedemptionKey(c.Key)
			}
		}
	}
	for i := range logRows {
		logRows[i].Amount = float64(logRows[i].Quota) / qpu
	}
	rows = append(rows, logRows...)

	// 支付订单没有用户名，不限用户导出时补上（只有管理员导出会输出用户名）。
	if f.Admin && f.UserId == 0 && len(usernames) > 0 {
		ids := make([]int, 0, len(usernames))
		for id := range usernames {
			ids = append(ids, id)
		}
		var users []User
		if err = DB.WithContext(ctx).Select("id", "username").Where("id IN ?", ids).Find(&users).Error; err == nil {
			for _, u := range users {
				usernames[u.Id] = u.Username
			}
			for i := range rows {
				if rows[i].Kind == RechargeKindPayment {
					rows[i].Username = usernames[rows[i].UserId]
				}
			}
		}
	}

	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].CreatedAt != rows[j].CreatedAt {
			return rows[i].CreatedAt < rows[j].CreatedAt
		}
		return rows[i].sortKey < rows[j].sortKey
	})
	truncated = logTruncated || len(orders) > rechargeExportRowLimit
	if len(rows) > rechargeExportRowLimit {
		rows = rows[:rechargeExportRowLimit]
		truncated = true
	}
	return rows, truncated, nil
}

// readRechargeLogs 读出 type=1/3/4 的日志并解析；返回值 redemptionIDs 的 key 是 rows 的下标。
func readRechargeLogs(ctx context.Context, f UserLogExportFilter) (rows []RechargeExportRow, redemptionIDs map[int]int, truncated bool, err error) {
	redemptionIDs = map[int]int{}
	snapshot := LOG_DB.WithContext(ctx).Begin(&sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if snapshot.Error != nil {
		common.SysError("failed to export recharge logs: " + snapshot.Error.Error())
		return nil, nil, false, errRechargeQuery
	}
	defer snapshot.Rollback()

	columns := []string{"logs.id", "logs.user_id", "logs.username", "logs.created_at", "logs.type", "logs.content"}
	types := []int{LogTypeTopup, LogTypeManage, LogTypeSystem}
	read := 0
	consume := func(batch []*Log) {
		for _, l := range batch {
			row, rid, ok := classifyRechargeLog(l)
			if !ok {
				continue
			}
			if rid > 0 {
				redemptionIDs[len(rows)] = rid
			}
			rows = append(rows, row)
		}
	}

	if f.UserId > 0 {
		tx := snapshot.Table("logs FORCE INDEX (`idx_logs_user_created_id`)").Select(columns).
			Where("logs.user_id = ?", f.UserId).Where("logs.type IN ?", types)
		if f.StartTimestamp != 0 {
			tx = tx.Where("logs.created_at >= ?", f.StartTimestamp)
		}
		if f.EndTimestamp != 0 {
			tx = tx.Where("logs.created_at <= ?", f.EndTimestamp)
		}
		var batch []*Log
		if err = tx.Order("logs.created_at asc, logs.id asc").Limit(rechargeExportRowLimit + 1).Find(&batch).Error; err != nil {
			common.SysError("failed to export recharge logs: " + err.Error())
			return nil, nil, false, errRechargeQuery
		}
		if len(batch) > rechargeExportRowLimit {
			batch, truncated = batch[:rechargeExportRowLimit], true
		}
		consume(batch)
		return rows, redemptionIDs, truncated, nil
	}

	// 不限用户：必须有时间段（导出入口已校验），按天分段，每段是 (created_at, type) 索引上的一小段范围。
	if f.StartTimestamp <= 0 || f.EndTimestamp < f.StartTimestamp {
		return nil, nil, false, common.NewMessage(LogExportAllUsersNeedsRange)
	}
	for lo := f.StartTimestamp; lo <= f.EndTimestamp; lo += rechargeExportWindowSeconds {
		hi := min(lo+rechargeExportWindowSeconds-1, f.EndTimestamp)
		var batch []*Log
		err = snapshot.Table("logs FORCE INDEX (`idx_created_at_type`)").Select(columns).
			Where("logs.created_at >= ? AND logs.created_at <= ?", lo, hi).Where("logs.type IN ?", types).
			Order("logs.created_at asc, logs.id asc").Limit(rechargeExportRowLimit - read + 1).Find(&batch).Error
		if err != nil {
			common.SysError("failed to export recharge logs: " + err.Error())
			return nil, nil, false, errRechargeQuery
		}
		if read+len(batch) > rechargeExportRowLimit {
			batch, truncated = batch[:rechargeExportRowLimit-read], true
		}
		read += len(batch)
		consume(batch)
		if truncated {
			break
		}
	}
	return rows, redemptionIDs, truncated, nil
}
