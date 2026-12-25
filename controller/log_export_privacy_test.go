package controller

import (
	"archive/zip"
	"bytes"
	"io"
	"testing"

	"eflow.local/new-api/common"
	"eflow.local/new-api/model"
	"eflow.local/new-api/pkg/billingbreakdown"
	"github.com/stretchr/testify/require"
)

// eflow: 导出里不得出现任何上游信息或管理员字段。构造一条把所有上游、管理员字段都填上的日志，
// 按值在四份 CSV 里搜索，一个都不能出现；只允许会话指纹（key_fp）与来源类别。
func TestUserLogsExportLeaksNoUpstreamOrAdminFields(t *testing.T) {
	unit := int(common.GetQuotaPerUnit())
	b := &billingbreakdown.Breakdown{
		Mode: billingbreakdown.ModeRatio, ModelRatio: 1, GroupRatio: 1,
		Items:   []billingbreakdown.Item{billingbreakdown.RatioTokenItem("p", "Input", 1000, 1, 1, common.GetQuotaPerUnit())},
		Session: &billingbreakdown.Session{Fingerprint: "abcd1234", Source: billingbreakdown.SessionSourceCode("gjson", "SECRET-KEYKEY", "secret.path.value")},
	}
	b.Finish(1000, common.GetQuotaPerUnit())
	other := map[string]any{
		"model_ratio": 1, "completion_ratio": 1, "group_ratio": 1,
		"channel_id": 98765, "channel_name": "SECRET-CHANNEL", "channel_type": 4747,
		"is_model_mapped": true, "upstream_model_name": "SECRET-UPSTREAM-MODEL",
		"response_model":      map[string]any{"requested_model": "gpt", "returned_model": "SECRET-RESP", "upstream_model": "SECRET-RESP-UP"},
		"reject_reason":       "SECRET-REJECT-TOP",
		"po":                  []string{"SECRET-PARAM-OVERRIDE"},
		"stream_status":       map[string]any{"status": "error", "errors": []string{"SECRET-STREAM-ERR"}},
		"upstream_error_type": "SECRET-UPERR", "upstream_error_code": "SECRET-UPCODE",
		"admin_info": map[string]any{
			"use_channel":        []int{98765},
			"local_count_tokens": true,
			"search_counts":      map[string]any{"responses_web_search": map[string]any{"upstream_requests": 4242, "local_calls": 4747}},
			"settlement_failure": map[string]any{"expected_quota": 98765, "pre_consumed_quota": 4242},
			"is_multi_key":       true, "multi_key_index": 4242,
			"protocol_attempts": []map[string]any{{"channel_id": 98765, "mode": "SECRET-MODE", "fallback_reason": "SECRET-FALLBACK"}},
			"reject_reason":     "SECRET-REJECT",
			"caller_ip":         "10.9.8.7",
			"admin_username":    "SECRET-ADMIN",
			"channel_affinity": map[string]any{
				"rule_name": "SECRET-RULE", "reason": "SECRET-RULE-REASON", "using_group": "SECRET-AFF-GROUP",
				"selected_group": "SECRET-SELECTED", "key_hint": "SECRET-HINT", "key_key": "SECRET-KEYKEY",
				"key_path": "secret.path.value", "key_source": "gjson", "key_fp": "abcd1234",
				"override_template": map[string]any{"x": "SECRET-TEMPLATE"}, "channel_id": 98765,
			},
		},
		"root_info":  map[string]any{"x": "SECRET-ROOT"},
		"audit_info": []string{"SECRET-AUDIT"},
	}
	settled := map[string]any{}
	for k, v := range other {
		settled[k] = v
	}
	settled[billingbreakdown.OtherKey] = b
	logs := []*model.Log{
		{Type: model.LogTypeConsume, UserId: 31, Username: "SECRET-USERNAME", ModelName: "gpt", ChannelId: 98765, ChannelName: "SECRET-CHANNEL",
			PromptTokens: 1000, Quota: 1000, Ip: "10.1.2.3", Content: "SECRET-CONTENT", Other: mustJSON(t, other)},
		{Type: model.LogTypeConsume, UserId: 31, Username: "SECRET-USERNAME", ModelName: "gpt", ChannelId: 98765,
			PromptTokens: 1000, Quota: 1000, Other: mustJSON(t, settled)},
		{Type: model.LogTypeError, UserId: 31, ModelName: "gpt", ChannelId: 98765, Content: "SECRET-ERROR-CONTENT", Other: mustJSON(t, other)},
	}
	recharges := []model.RechargeExportRow{{CreatedAt: 1, UserId: 31, Kind: model.RechargeKindAdminAdd, Quota: unit, QuotaKnown: true, Amount: 1, IntoBalance: true, Note: "管理员增加用户额度 ＄1.000000 额度"}}

	secrets := []string{
		"98765", "4747", "4242", "SECRET", "secret.path", "10.9.8.7", "10.1.2.3",
	}
	check := func(filter model.UserLogExportFilter, allowUsername bool) {
		zipBytes, err := buildUserLogsExportZip(filter, logs, false, recharges...)
		require.NoError(t, err)
		zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
		require.NoError(t, err)
		require.Len(t, zr.File, 4)
		all := ""
		for _, f := range zr.File {
			rc, err := f.Open()
			require.NoError(t, err)
			data, err := io.ReadAll(rc)
			require.NoError(t, err)
			require.NoError(t, rc.Close())
			all += string(data)
		}
		text := all
		if allowUsername {
			require.Contains(t, all, "SECRET-USERNAME")
			text = string(bytes.ReplaceAll([]byte(all), []byte("SECRET-USERNAME"), nil))
		}
		for _, s := range secrets {
			require.NotContains(t, text, s, "export must not contain %q", s)
		}
		require.Contains(t, all, "abcd1234", "the session fingerprint is exported")
		require.Contains(t, all, "请求体字段")
	}
	check(model.UserLogExportFilter{UserId: 31}, false)
	check(model.UserLogExportFilter{Admin: true, UserId: 31, ChannelId: 98765}, false)
	check(model.UserLogExportFilter{Admin: true, StartTimestamp: 1, EndTimestamp: 2}, true)
}
