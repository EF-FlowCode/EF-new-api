package service

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"eflow.local/new-api/model"
	host "eflow.local/new-api/relay/channel/task/jsplugin"
	management "eflow.local/new-api/service/taskplugin"
	"github.com/stretchr/testify/require"
)

const pricingRejection = `{"error":{"message":"configure a positive per-second video price for this model and resolution in the channel","type":"video_price_not_configured"}}`

func savedSubmitResponse(t *testing.T, status int, body string) string {
	t.Helper()
	var decoded any
	if body != "" {
		require.NoError(t, json.Unmarshal([]byte(body), &decoded))
	}
	raw, err := json.Marshal(host.Response{Status: status, Headers: map[string]string{"Content-Type": "application/json"}, Body: decoded})
	require.NoError(t, err)
	return string(raw)
}

func TestPluginSubmitRejectionClassification(t *testing.T) {
	for _, tc := range []struct {
		name     string
		status   int
		body     string
		rejected bool
	}{
		{"503 structured pricing refusal", 503, pricingRejection, true},
		{"400 openai error", 400, `{"error":{"message":"invalid duration","type":"invalid_request_error"}}`, true},
		{"401 string error", 401, `{"error":"invalid api key"}`, true},
		{"422 code and message", 422, `{"code":"InvalidParameter","message":"resolution unsupported","request_id":"r1"}`, true},
		{"429 numeric code", 429, `{"code":1302,"message":"rate limited"}`, true},
		{"500 structured stays unknown", 500, `{"error":{"message":"do request failed","type":"new_api_error"}}`, false},
		{"502 stays unknown", 502, `{"error":{"message":"bad gateway"}}`, false},
		{"504 stays unknown", 504, `{"error":{"message":"gateway timeout"}}`, false},
		{"409 stays unknown", 409, `{"error":{"message":"conflict"}}`, false},
		{"503 without structured error", 503, `{"status":"unavailable"}`, false},
		{"503 plain string body", 503, `"service unavailable"`, false},
		{"503 empty message", 503, `{"error":{"message":"  ","type":"x"}}`, false},
		{"503 timeout message", 503, `{"error":{"message":"upstream request timed out"}}`, false},
		{"400 with task id", 400, `{"id":"cgt-123","error":{"message":"bad"}}`, false},
		{"400 with nested task id", 400, `{"output":{"task_id":"t-1"},"code":"Throttling","message":"busy"}`, false},
		{"400 code zero", 400, `{"code":0,"message":"ok"}`, false},
		{"2xx is not a rejection", 200, pricingRejection, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var body any
			require.NoError(t, json.Unmarshal([]byte(tc.body), &body))
			reason, rejected := PluginSubmitRejection(host.Response{Status: tc.status, Body: body})
			require.Equal(t, tc.rejected, rejected)
			if rejected {
				require.NotEmpty(t, reason)
			}
		})
	}
	reason, rejected := PluginSubmitRejection(host.Response{Status: 400, Body: map[string]any{"error": map[string]any{"message": "see https://api.supplier.example.com/v1/docs for " + strings.Repeat("x", 400)}}})
	require.True(t, rejected)
	require.NotContains(t, reason, "supplier.example.com")
	require.LessOrEqual(t, len([]rune(reason)), pluginRejectionReasonLimit+1)

	// eflow: a Cloudflare challenge page (HTML body, so Body is nil) never
	// reached the provider; it is a refusal regardless of the body.
	challenge := map[string]string{"Cf-Mitigated": "challenge", "Content-Type": "text/html; charset=UTF-8"}
	reason, rejected = PluginSubmitRejection(host.Response{Status: 403, Headers: challenge})
	require.True(t, rejected)
	require.Equal(t, pluginCDNChallengeReason, reason)
	_, rejected = PluginSubmitRejection(host.Response{Status: 403, Headers: map[string]string{"cf-mitigated": " Challenge "}})
	require.True(t, rejected, "header name and value are case-insensitive")
	_, rejected = PluginSubmitRejection(host.Response{Status: 403, Headers: map[string]string{"Content-Type": "text/html"}})
	require.False(t, rejected, "an HTML 403 without the challenge marker stays unknown")
	_, rejected = PluginSubmitRejection(host.Response{Status: 502, Headers: challenge})
	require.False(t, rejected, "ambiguous statuses stay unknown even with the marker")
	_, rejected = PluginSubmitRejection(host.Response{Status: 200, Headers: challenge})
	require.False(t, rejected)
}

// Recovery of an already stuck SUBMIT_UNKNOWN task whose saved response is an
// explicit refusal fails the task and refunds it exactly once.
func TestPluginRecoveryRefundsExplicitRejectionOnceMySQL(t *testing.T) {
	task := recoveryTask(t, "response")
	saved := savedSubmitResponse(t, 503, pricingRejection)
	require.NoError(t, model.DB.Model(&model.TaskPluginSubmission{}).Where("task_id = ?", task.ID).Update("response", saved).Error)
	before := getUserQuota(t, task.UserId)
	logsBefore := countLogs(t)

	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = RecoverPluginSubmission(t.Context(), management.Default, task.ID)
		}()
	}
	wg.Wait()
	recoverPluginSubmissions(t.Context())

	got := reloadCompletion(t, task.ID)
	require.EqualValues(t, model.TaskStatusFailure, got.Status)
	require.Zero(t, got.Quota)
	require.Contains(t, got.FailReason, "per-second video price")
	require.Equal(t, before+task.Quota, getUserQuota(t, task.UserId))
	require.Equal(t, getUserQuota(t, task.UserId), getTokenRemainQuota(t, task.PrivateData.TokenId))
	require.EqualValues(t, logsBefore+1, countLogs(t))
	sub, err := model.GetPluginSubmission(t.Context(), task.ID)
	require.NoError(t, err)
	require.Equal(t, "rejected", sub.Phase)
	reviews, err := model.ReadPluginReviews(t.Context(), task.ID)
	require.NoError(t, err)
	require.Len(t, reviews, 1)
	require.Equal(t, "provider_rejected", reviews[0].Action)

	// A Root review prepared before the automatic rejection cannot refund again.
	_, err = PreviewPluginTaskReview(t.Context(), management.Default, task.UserId, task.ID, PluginReviewRequest{Revision: got.Revision, Action: "refund", Reason: "late", Evidence: "late", Confirmed: true})
	require.Error(t, err)
	require.Equal(t, before+task.Quota, getUserQuota(t, task.UserId))
}

// The ops path: a task refunded by a Root review is never refunded again by
// recovery, whether the review lands first or a preview raced the recovery.
func TestPluginRecoveryRejectionAfterReviewMySQL(t *testing.T) {
	for _, mode := range []string{"review_first", "preview_then_recovery"} {
		t.Run(mode, func(t *testing.T) {
			task := recoveryTask(t, "response")
			saved := savedSubmitResponse(t, 503, pricingRejection)
			require.NoError(t, model.DB.Model(&model.TaskPluginSubmission{}).Where("task_id = ?", task.ID).Update("response", saved).Error)
			before := getUserQuota(t, task.UserId)
			logsBefore := countLogs(t)
			review, err := PreviewPluginTaskReview(t.Context(), management.Default, task.UserId, task.ID, PluginReviewRequest{Revision: task.Revision, Action: "refund", Reason: "provider checked", Evidence: "confirmed non-acceptance", Confirmed: true})
			require.NoError(t, err)
			if mode == "review_first" {
				_, err = ConfirmPluginTaskReview(t.Context(), task.UserId, review.OperationID)
				require.NoError(t, err)
				_, err = RecoverPluginSubmission(t.Context(), management.Default, task.ID)
				require.Error(t, err, "a reviewed submission has no recoverable response")
				recoverPluginSubmissions(t.Context())
			} else {
				recovered, err := RecoverPluginSubmission(t.Context(), management.Default, task.ID)
				require.NoError(t, err)
				require.EqualValues(t, model.TaskStatusFailure, recovered.Status)
				_, err = ConfirmPluginTaskReview(t.Context(), task.UserId, review.OperationID)
				require.ErrorIs(t, err, model.ErrPluginSubmissionConflict)
			}
			got := reloadCompletion(t, task.ID)
			require.EqualValues(t, model.TaskStatusFailure, got.Status)
			require.Equal(t, before+task.Quota, getUserQuota(t, task.UserId))
			require.EqualValues(t, logsBefore+1, countLogs(t))
		})
	}
}

// Ambiguous outcomes keep the reservation for reconciliation.
func TestPluginRecoveryKeepsAmbiguousOutcomesMySQL(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
	}{
		{"500 structured", 500, `{"error":{"message":"do request failed"}}`},
		{"504 gateway", 504, `{"error":{"message":"gateway timeout"}}`},
		{"503 unstructured", 503, `{"status":"unavailable"}`},
		{"400 with task id", 400, `{"id":"cgt-1","error":{"message":"bad"}}`},
		{"2xx without id", 200, `{"status":"queued"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			task := recoveryTask(t, "response")
			require.NoError(t, model.DB.Model(&model.TaskPluginSubmission{}).Where("task_id = ?", task.ID).Update("response", savedSubmitResponse(t, tc.status, tc.body)).Error)
			before := getUserQuota(t, task.UserId)
			_, err := RecoverPluginSubmission(t.Context(), management.Default, task.ID)
			require.Error(t, err)
			recoverPluginSubmissions(t.Context())
			got := reloadCompletion(t, task.ID)
			require.EqualValues(t, model.TaskStatusSubmitUnknown, got.Status)
			require.Equal(t, task.Quota, got.Quota)
			require.Equal(t, before, getUserQuota(t, task.UserId))
		})
	}
}
