package service

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"eflow.local/new-api/constant"
	"eflow.local/new-api/model"
	host "eflow.local/new-api/relay/channel/task/jsplugin"
	"github.com/stretchr/testify/require"
)

func TestClassifyPollHTTP(t *testing.T) {
	for status, want := range map[int]string{
		200: pollClassOK, 204: pollClassOK,
		404: pollClassNotFound, 410: pollClassNotFound,
		401: pollClassAuth, 403: pollClassAuth,
		429: pollClassTransient, 500: pollClassTransient, 502: pollClassTransient, 503: pollClassTransient,
		400: pollClassOtherClient, 409: pollClassOtherClient, 422: pollClassOtherClient,
		0: pollClassTransient, 302: pollClassTransient,
	} {
		require.Equal(t, want, classifyPollHTTP(status), "HTTP %d", status)
	}
}

type pollStep struct {
	status int
	body   string
}

// pollFailureServer serves a happyhorse query endpoint whose response is
// swapped between polling rounds.
func pollFailureServer(t *testing.T, step *atomic.Pointer[pollStep], calls *atomic.Int32) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		require.Equal(t, "/api/v1/tasks/provider-id", r.URL.Path)
		s := step.Load()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(s.status)
		_, _ = io.WriteString(w, s.body)
	}))
	t.Cleanup(srv.Close)
	return srv
}

// pollOnce reloads the task from SQL, like the polling loop does each round.
func pollOnce(t *testing.T, ch *model.Channel, id int64, executor host.Executor) error {
	t.Helper()
	var task model.Task
	require.NoError(t, model.DB.First(&task, id).Error)
	return updateVideoSingleTaskWithExecutor(t.Context(), ch, task.TaskID, map[string]*model.Task{task.TaskID: &task}, executor)
}

func loadTask(t *testing.T, id int64) model.Task {
	t.Helper()
	var task model.Task
	require.NoError(t, model.DB.First(&task, id).Error)
	return task
}

func countRefundLogs(t *testing.T, taskID string) int64 {
	t.Helper()
	var n int64
	require.NoError(t, model.DB.Model(&model.Log{}).Where("type = ? AND other LIKE ?", model.LogTypeRefund, "%"+taskID+"%").Count(&n).Error)
	return n
}

func TestTaskPollNotFoundRefundsOnceMySQL(t *testing.T) {
	for _, status := range []int{http.StatusNotFound, http.StatusGone} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			saved, ch := setupAllPluginPoll(t, "happyhorse", "")
			var step atomic.Pointer[pollStep]
			var calls atomic.Int32
			step.Store(&pollStep{status, `{"code":"NotFound","message":"task not found"}`})
			srv := pollFailureServer(t, &step, &calls)
			ch.BaseURL = &srv.URL
			executor := host.Executor{Client: srv.Client(), ValidateURL: func(string) error { return nil }}

			// Two workers racing with the same stale pre-terminal snapshot: one CAS wins.
			for range 2 {
				copy := *saved
				require.NoError(t, updateVideoSingleTaskWithExecutor(t.Context(), ch, copy.TaskID, map[string]*model.Task{copy.TaskID: &copy}, executor))
			}
			persisted := loadTask(t, saved.ID)
			require.Equal(t, model.TaskStatus(model.TaskStatusFailure), persisted.Status)
			require.Equal(t, "100%", persisted.Progress)
			require.Contains(t, persisted.FailReason, "上游任务不存在")
			require.Zero(t, persisted.Quota)
			require.Equal(t, 1400, getUserQuota(t, 40))
			require.Equal(t, 1400, getTokenRemainQuota(t, 40))
			require.EqualValues(t, 1, countRefundLogs(t, saved.TaskID))

			// A later poll of the already-failed row must not refund again.
			require.Error(t, pollOnce(t, ch, saved.ID, executor))
			require.Equal(t, 1400, getUserQuota(t, 40))
			require.Equal(t, 1400, getTokenRemainQuota(t, 40))
			require.EqualValues(t, 1, countRefundLogs(t, saved.TaskID))
			require.Equal(t, model.TaskStatus(model.TaskStatusFailure), loadTask(t, saved.ID).Status)
		})
	}
}

func TestTaskPollFailuresBoundedMySQL(t *testing.T) {
	old := constant.TaskPollMaxFailures
	constant.TaskPollMaxFailures = 3
	t.Cleanup(func() { constant.TaskPollMaxFailures = old })
	for _, tc := range []struct {
		name  string
		step  pollStep
		class string
	}{
		{"rate_limited", pollStep{429, `{"code":"Throttling"}`}, pollClassTransient},
		{"server_error", pollStep{503, `{"code":"InternalError"}`}, pollClassTransient},
		{"auth", pollStep{401, `{"code":"InvalidApiKey"}`}, pollClassAuth},
		{"html_gateway_error", pollStep{502, `<html>bad gateway</html>`}, pollClassTransient},
		{"non_json_2xx", pollStep{200, `<html>maintenance</html>`}, pollClassUnrecognized},
		// happyhorse maps an unknown body to QUEUED; on a non-2xx 4xx that is unrecognized.
		{"other_client_non_terminal", pollStep{400, `{"code":"InvalidParameter"}`}, pollClassUnrecognized},
	} {
		t.Run(tc.name, func(t *testing.T) {
			saved, ch := setupAllPluginPoll(t, "happyhorse", "")
			var step atomic.Pointer[pollStep]
			var calls atomic.Int32
			step.Store(&tc.step)
			srv := pollFailureServer(t, &step, &calls)
			ch.BaseURL = &srv.URL
			executor := host.Executor{Client: srv.Client(), ValidateURL: func(string) error { return nil }}

			for want := 1; want < 3; want++ {
				require.Error(t, pollOnce(t, ch, saved.ID, executor))
				persisted := loadTask(t, saved.ID)
				require.Equal(t, model.TaskStatus(model.TaskStatusInProgress), persisted.Status, "below the bound the task stays in progress")
				require.Equal(t, want, persisted.PrivateData.PollFailures)
				require.Equal(t, 400, persisted.Quota)
				require.Equal(t, saved.Data, persisted.Data, "failed polls must not overwrite task data")
				require.Equal(t, 1000, getUserQuota(t, 40))
			}
			require.NoError(t, pollOnce(t, ch, saved.ID, executor))
			persisted := loadTask(t, saved.ID)
			require.Equal(t, model.TaskStatus(model.TaskStatusFailure), persisted.Status)
			require.Contains(t, persisted.FailReason, "任务轮询连续失败 3 次")
			require.Contains(t, persisted.FailReason, tc.class)
			require.NotContains(t, persisted.FailReason, srv.URL, "fail_reason must not leak the channel address")
			require.Zero(t, persisted.Quota)
			require.Equal(t, 1400, getUserQuota(t, 40))
			require.Equal(t, 1400, getTokenRemainQuota(t, 40))
			require.EqualValues(t, 1, countRefundLogs(t, saved.TaskID))

			_ = pollOnce(t, ch, saved.ID, executor) // already failed: no-op either way
			require.Equal(t, 1400, getUserQuota(t, 40))
			require.EqualValues(t, 1, countRefundLogs(t, saved.TaskID))
		})
	}
}

func TestTaskPollTransportFailureCountsMySQL(t *testing.T) {
	saved, ch := setupAllPluginPoll(t, "happyhorse", "")
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close() // connection refused
	ch.BaseURL = &url
	executor := host.Executor{Client: http.DefaultClient, ValidateURL: func(string) error { return nil }}
	err := pollOnce(t, ch, saved.ID, executor)
	require.ErrorContains(t, err, pollClassTransport)
	persisted := loadTask(t, saved.ID)
	require.Equal(t, model.TaskStatus(model.TaskStatusInProgress), persisted.Status)
	require.Equal(t, 1, persisted.PrivateData.PollFailures)
	require.Equal(t, 1000, getUserQuota(t, 40))
}

func TestTaskPollFailuresResetOnValidPollMySQL(t *testing.T) {
	saved, ch := setupAllPluginPoll(t, "happyhorse", "")
	var step atomic.Pointer[pollStep]
	var calls atomic.Int32
	step.Store(&pollStep{503, `{}`})
	srv := pollFailureServer(t, &step, &calls)
	ch.BaseURL = &srv.URL
	executor := host.Executor{Client: srv.Client(), ValidateURL: func(string) error { return nil }}
	for range 2 {
		require.Error(t, pollOnce(t, ch, saved.ID, executor))
	}
	require.Equal(t, 2, loadTask(t, saved.ID).PrivateData.PollFailures)

	step.Store(&pollStep{200, `{"output":{"task_status":"RUNNING"}}`})
	require.NoError(t, pollOnce(t, ch, saved.ID, executor))
	persisted := loadTask(t, saved.ID)
	require.Equal(t, model.TaskStatus(model.TaskStatusInProgress), persisted.Status)
	require.Zero(t, persisted.PrivateData.PollFailures)
	require.True(t, strings.Contains(string(persisted.Data), "RUNNING"))

	// A terminal answer on a non-2xx 4xx is still applied.
	step.Store(&pollStep{400, `{"output":{"task_status":"FAILED","message":"rejected"}}`})
	require.NoError(t, pollOnce(t, ch, saved.ID, executor))
	persisted = loadTask(t, saved.ID)
	require.Equal(t, model.TaskStatus(model.TaskStatusFailure), persisted.Status)
	require.Equal(t, 1400, getUserQuota(t, 40))
	require.EqualValues(t, 1, countRefundLogs(t, saved.TaskID))
}

func TestTaskPollFailuresDisabledMySQL(t *testing.T) {
	old := constant.TaskPollMaxFailures
	constant.TaskPollMaxFailures = 0
	t.Cleanup(func() { constant.TaskPollMaxFailures = old })
	saved, ch := setupAllPluginPoll(t, "happyhorse", "")
	var step atomic.Pointer[pollStep]
	var calls atomic.Int32
	step.Store(&pollStep{503, `{}`})
	srv := pollFailureServer(t, &step, &calls)
	ch.BaseURL = &srv.URL
	executor := host.Executor{Client: srv.Client(), ValidateURL: func(string) error { return nil }}
	for range 3 {
		require.Error(t, pollOnce(t, ch, saved.ID, executor))
	}
	persisted := loadTask(t, saved.ID)
	require.Equal(t, model.TaskStatus(model.TaskStatusInProgress), persisted.Status)
	require.Equal(t, 3, persisted.PrivateData.PollFailures)
	require.Equal(t, 1000, getUserQuota(t, 40))
}

func TestTaskPollBillingPendingIgnoresFailuresMySQL(t *testing.T) {
	saved, ch := setupAllPluginPoll(t, "happyhorse", "")
	require.NoError(t, model.DB.Model(&model.Task{}).Where("id = ?", saved.ID).Update("status", model.TaskStatusBillingPending).Error)
	var step atomic.Pointer[pollStep]
	var calls atomic.Int32
	step.Store(&pollStep{404, `{}`})
	srv := pollFailureServer(t, &step, &calls)
	ch.BaseURL = &srv.URL
	executor := host.Executor{Client: srv.Client(), ValidateURL: func(string) error { return nil }}
	_ = pollOnce(t, ch, saved.ID, executor)
	persisted := loadTask(t, saved.ID)
	require.Equal(t, model.TaskStatus(model.TaskStatusBillingPending), persisted.Status, "provider success awaiting billing is never failed by polling")
	require.Zero(t, persisted.PrivateData.PollFailures)
	require.Equal(t, 1000, getUserQuota(t, 40))
}

func TestTaskPollBatchClassificationMySQL(t *testing.T) {
	old := constant.TaskPollMaxFailures
	constant.TaskPollMaxFailures = 2
	t.Cleanup(func() { constant.TaskPollMaxFailures = old })
	for _, tc := range []struct {
		name   string
		status int
	}{{"not_found", 404}, {"transient", 503}} {
		t.Run(tc.name, func(t *testing.T) {
			saved, ch := setupAllPluginPoll(t, "sunoapi", "")
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				require.Equal(t, "/suno/fetch", r.URL.Path)
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, `{"code":"error"}`)
			}))
			defer srv.Close()
			ch.BaseURL = &srv.URL
			executor := host.Executor{Client: srv.Client(), ValidateURL: func(string) error { return nil }}
			poll := func() {
				task := loadTask(t, saved.ID)
				require.NoError(t, updatePluginBatchTasksWithExecutor(t.Context(), ch, []string{task.TaskID}, map[string]*model.Task{task.TaskID: &task}, executor))
			}
			poll()
			persisted := loadTask(t, saved.ID)
			if tc.status == 404 {
				require.Equal(t, model.TaskStatus(model.TaskStatusFailure), persisted.Status)
				require.Equal(t, 1400, getUserQuota(t, 40))
				require.EqualValues(t, 1, countRefundLogs(t, saved.TaskID))
				return
			}
			require.Equal(t, model.TaskStatus(model.TaskStatusInProgress), persisted.Status)
			require.Equal(t, 1, persisted.PrivateData.PollFailures)
			require.Equal(t, 1000, getUserQuota(t, 40))
			poll()
			persisted = loadTask(t, saved.ID)
			require.Equal(t, model.TaskStatus(model.TaskStatusFailure), persisted.Status)
			require.Equal(t, 1400, getUserQuota(t, 40))
			poll()
			require.EqualValues(t, 1, countRefundLogs(t, saved.TaskID))
		})
	}
}
