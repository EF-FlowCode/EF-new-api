package relay

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"eflow.local/new-api/dto"
	"eflow.local/new-api/model"
	"eflow.local/new-api/plugins"
	host "eflow.local/new-api/relay/channel/task/jsplugin"
	relaycommon "eflow.local/new-api/relay/common"
	management "eflow.local/new-api/service/taskplugin"
	"eflow.local/new-api/setting/ratio_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// An explicit upstream refusal without a task id is a definite failure at
// submit time: the reservation is refunded once and the client gets the
// (masked) upstream reason instead of a pending-reconciliation conflict.
func TestPluginSubmitRejectionAndPendingMessagesMySQL(t *testing.T) {
	for _, mode := range []string{"rejected", "rejected_with_key", "unknown", "unknown_with_key", "cf_challenge"} {
		t.Run(mode, func(t *testing.T) {
			source, err := plugins.Source("happyhorse")
			require.NoError(t, err)
			m := durableTestManager(t, "happyhorse", source, 58)
			require.NoError(t, m.BindProduction(t.Context(), 58, management.ProductionBindingRequest{Key: "happyhorse", Version: "1.0.0", Enabled: true}))
			old := ratio_setting.ModelPrice2JSONString()
			t.Cleanup(func() { require.NoError(t, ratio_setting.UpdateModelPriceByJSONString(old)) })
			require.NoError(t, ratio_setting.UpdateModelPriceByJSONString(`{"happyhorse-1.0-t2v":0.001}`))
			var calls atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if strings.HasPrefix(mode, "unknown") {
					// 500 with a structured body stays ambiguous.
					w.WriteHeader(http.StatusInternalServerError)
					_, _ = io.WriteString(w, `{"error":{"message":"do request failed"}}`)
					return
				}
				if mode == "cf_challenge" {
					// eflow: a Cloudflare challenge page (HTML) never reached the provider.
					w.Header().Set("Cf-Mitigated", "challenge")
					w.Header().Set("Content-Type", "text/html; charset=UTF-8")
					w.WriteHeader(http.StatusForbidden)
					_, _ = io.WriteString(w, `<!DOCTYPE html><html><head><title>Just a moment...</title></head></html>`)
					return
				}
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = io.WriteString(w, `{"error":{"message":"configure a positive per-second video price for this model and resolution in the channel, see https://api.supplier.example.com/docs","type":"video_price_not_configured"}}`)
			}))
			defer srv.Close()
			withKey := strings.HasSuffix(mode, "with_key")
			submit := func() *dto.TaskError {
				c, _ := gin.CreateTestContext(httptest.NewRecorder())
				c.Request = httptest.NewRequest("POST", "/v1/videos", strings.NewReader(`{"model":"happyhorse-1.0-t2v","prompt":"test","seconds":5}`))
				c.Request.Header.Set("Content-Type", "application/json")
				if withKey {
					c.Request.Header.Set("Idempotency-Key", "key-"+mode)
				}
				info := &relaycommon.RelayInfo{UserId: 1, TokenId: 1, OriginModelName: "happyhorse-1.0-t2v", UsingGroup: "default", ChannelMeta: &relaycommon.ChannelMeta{ChannelId: 58, ChannelType: 1001, ChannelBaseUrl: srv.URL, ApiKey: "provider-key"}}
				_, e := relayPluginTaskSubmitWithExecutor(c, info, "1001", m, host.Executor{Client: srv.Client(), ValidateURL: func(string) error { return nil }})
				return e
			}
			e := submit()
			require.NotNil(t, e)
			require.True(t, e.SkipRetry)
			require.EqualValues(t, 1, calls.Load())
			var task model.Task
			require.NoError(t, model.DB.First(&task).Error)
			require.Equal(t, map[string]any{"task_id": task.TaskID}, e.Data)
			var user model.User
			var token model.Token
			require.NoError(t, model.DB.First(&user, 1).Error)
			require.NoError(t, model.DB.First(&token, 1).Error)
			var logs []model.Log
			require.NoError(t, model.LOG_DB.Order("id").Find(&logs).Error)

			if strings.HasPrefix(mode, "unknown") {
				require.Equal(t, "plugin_submission_unknown", e.Code)
				require.Equal(t, http.StatusConflict, e.StatusCode)
				require.Equal(t, withKey, strings.Contains(e.Message, "Idempotency-Key"), e.Message)
				require.Contains(t, e.Message, task.TaskID)
				require.EqualValues(t, model.TaskStatusSubmitUnknown, task.Status)
				require.Equal(t, 100000000-2500, user.Quota)
				require.Len(t, logs, 1)
				// eflow: the pending evidence references the key, never stores it.
				sub, err := model.GetPluginSubmission(t.Context(), task.ID)
				require.NoError(t, err)
				require.NotEmpty(t, sub.ParseInput)
				require.NotContains(t, sub.ParseInput, "provider-key")
				require.Contains(t, sub.ParseInput, `"apiKeyRef"`)
				return
			}
			require.Equal(t, "plugin_submission_rejected", e.Code)
			if mode == "cf_challenge" {
				require.Equal(t, http.StatusForbidden, e.StatusCode, "the client response is rewritten to 502 by respondTaskError")
				require.Contains(t, e.Message, "CDN challenge")
				require.Contains(t, task.FailReason, "CDN challenge")
			} else {
				require.Equal(t, http.StatusServiceUnavailable, e.StatusCode)
				require.Contains(t, e.Message, "per-second video price")
				require.NotContains(t, e.Message, "supplier.example.com")
				require.Contains(t, task.FailReason, "per-second video price")
			}
			require.False(t, e.LocalError, "an upstream refusal is reported to channel health")
			require.NotContains(t, e.Message, "Idempotency-Key")
			require.EqualValues(t, model.TaskStatusFailure, task.Status)
			require.Zero(t, task.Quota)
			require.Equal(t, 100000000, user.Quota)
			require.Equal(t, 100000000, token.RemainQuota)
			require.Len(t, logs, 2, "reservation and refund")
			require.Equal(t, model.LogTypeRefund, logs[1].Type)
			require.Equal(t, 2500, logs[1].Quota)
			sub, err := model.GetPluginSubmission(t.Context(), task.ID)
			require.NoError(t, err)
			require.Equal(t, "rejected", sub.Phase)

			if withKey {
				// Replaying the same key never re-sends nor refunds again.
				e = submit()
				require.Equal(t, "plugin_submission_failed", e.Code)
				require.EqualValues(t, 1, calls.Load())
				require.NoError(t, model.DB.First(&user, 1).Error)
				require.Equal(t, 100000000, user.Quota)
			}
		})
	}
}
