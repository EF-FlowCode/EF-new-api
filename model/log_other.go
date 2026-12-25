package model

import (
	"encoding/json"

	"eflow.local/new-api/common"
	"eflow.local/new-api/internal/logmetadata"
	"gorm.io/gorm"
)

var privateLogOtherKeys = logmetadata.PrivateKeys()

// userHiddenUpstreamLogOtherKeys 是普通用户读日志时删掉的上游字段（管理员照常可见，存储不变）。
var userHiddenUpstreamLogOtherKeys = []string{
	"upstream_model_name",
	"is_model_mapped",
	"upstream_error_type",
	"upstream_error_code",
	"po",
	// 协议转换链会暴露上游实际使用的协议；用户侧界面本来就只给管理员显示。
	"request_conversion",
}

// userHiddenStreamStatusKeys 是 stream_status 里可能带上游报错原文的字段。普通用户只保留
// status / end_reason / error_count 这些通用状态，看得出“流中途中断、上游超时”，看不到上游细节。
var userHiddenStreamStatusKeys = []string{"end_error", "errors"}

func stripUserStreamStatus(fields map[string]json.RawMessage) {
	raw, ok := fields["stream_status"]
	if !ok {
		return
	}
	var status map[string]json.RawMessage
	if err := json.Unmarshal(raw, &status); err != nil || status == nil {
		delete(fields, "stream_status")
		return
	}
	for _, key := range userHiddenStreamStatusKeys {
		delete(status, key)
	}
	if data, err := json.Marshal(status); err == nil {
		fields["stream_status"] = data
	} else {
		delete(fields, "stream_status")
	}
}

// projectLogOther also handles historical flat metadata. RawMessage preserves
// token counts and other integers without converting them through float64.
func projectLogOther(value string, role int) string {
	return encodeLogOther(value, role, false)
}

// legacyRejectReason is only enabled for API responses. Keeping it out of
// storage also prevents older user-log readers from exposing the private value.
func encodeLogOther(value string, role int, legacyRejectReason bool) string {
	if value == "" {
		return ""
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(value), &fields); err != nil || fields == nil {
		return "{}"
	}
	if role < common.RoleAdminUser {
		for _, key := range privateLogOtherKeys {
			delete(fields, key)
		}
		delete(fields, "admin_info")
		delete(fields, "audit_info")
		delete(fields, "root_info")
		// eflow: 上游声明的响应模型和映射后的上游模型名会暴露供应商与模型映射，
		// 只给管理员排查用；管理员仍从顶层读取（前端 isResponseModelMismatch）。
		delete(fields, "response_model")
		// eflow: 其余上游字段同样只给管理员：映射后的上游模型名、上游错误类型 / 代码、
		// 渠道参数覆盖审计（po，是站点的渠道配置）。
		for _, key := range userHiddenUpstreamLogOtherKeys {
			delete(fields, key)
		}
		stripUserStreamStatus(fields)
	} else {
		var admin map[string]json.RawMessage
		_ = json.Unmarshal(fields["admin_info"], &admin)
		if admin == nil {
			admin = make(map[string]json.RawMessage)
		}
		for _, key := range privateLogOtherKeys {
			if raw, ok := fields[key]; ok {
				if _, exists := admin[key]; !exists {
					admin[key] = raw
				}
				delete(fields, key)
			}
		}
		if len(admin) > 0 {
			fields["admin_info"], _ = json.Marshal(admin)
		}
		if legacyRejectReason {
			if reason, exists := admin["reject_reason"]; exists {
				fields["reject_reason"] = reason
			}
		}
		if role < common.RoleRootUser {
			delete(fields, "root_info")
		}
	}
	data, err := json.Marshal(fields)
	if err != nil {
		return "{}"
	}
	return common.PublicErrorFieldsJSON(string(data))
}

func (log *Log) formatDiagnosticContent() {
	if log.Type == LogTypeError || log.Type == LogTypeRefund {
		log.Content = common.PublicErrorText(log.Content)
	}
}

// Include direct inserts and refund writers that bypass RecordErrorLog.
func (log *Log) BeforeCreate(_ *gorm.DB) error {
	log.formatDiagnosticContent()
	if log.Type == LogTypeError || log.Type == LogTypeRefund {
		log.Other = common.PublicErrorFieldsJSON(log.Other)
	}
	return nil
}

// All log writers share this boundary so privileged legacy keys are stored in
// admin_info instead of being introduced into the public top level again.
func marshalLogOther(other map[string]any) string {
	return projectLogOther(common.MapToJsonStr(other), common.RoleRootUser)
}

func FormatAdminLogs(logs []*Log, role int) {
	for _, log := range logs {
		log.formatDiagnosticContent()
		log.Other = encodeLogOther(log.Other, role, true)
	}
}
