package relay

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"eflow.local/new-api/model"
	"eflow.local/new-api/plugins"
	host "eflow.local/new-api/relay/channel/task/jsplugin"
	relaycommon "eflow.local/new-api/relay/common"
	management "eflow.local/new-api/service/taskplugin"
	"eflow.local/new-api/setting/ratio_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

var errPolicyRejectedForTest = errors.New("port 8090 is not allowed")

// eflow: a submission the outbound policy rejects before any network I/O is
// released as unsent — the reservation is refunded, no request reaches the
// provider, and the task never waits for a Root review.
func TestPluginSubmitPolicyRejectionIsRefundedAsUnsent(t *testing.T) {
	source, err := plugins.Source("happyhorse")
	require.NoError(t, err)
	m := durableTestManager(t, "happyhorse", source, 58)
	require.NoError(t, m.BindProduction(t.Context(), 58, management.ProductionBindingRequest{Key: "happyhorse", Version: "1.0.0", Factory: true, Enabled: true}))
	old := ratio_setting.ModelPrice2JSONString()
	t.Cleanup(func() { require.NoError(t, ratio_setting.UpdateModelPriceByJSONString(old)) })
	require.NoError(t, ratio_setting.UpdateModelPriceByJSONString(`{"happyhorse-1.0-t2v":0.001}`))

	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_, _ = io.WriteString(w, `{"output":{"task_id":"accepted"}}`)
	}))
	defer srv.Close()

	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("POST", "/v1/videos", strings.NewReader(`{"model":"happyhorse-1.0-t2v","prompt":"test","seconds":5}`))
	c.Request.Header.Set("Content-Type", "application/json")
	info := &relaycommon.RelayInfo{UserId: 1, TokenId: 1, OriginModelName: "happyhorse-1.0-t2v", UsingGroup: "default", ChannelMeta: &relaycommon.ChannelMeta{ChannelId: 58, ChannelType: 1001, ChannelBaseUrl: srv.URL, ApiKey: "provider-key"}}
	rejected := host.Executor{Client: srv.Client(), ValidateURL: func(string) error { return errPolicyRejectedForTest }}

	result, taskErr := relayPluginTaskSubmitWithExecutor(c, info, "1001", m, rejected)
	require.Nil(t, result)
	require.NotNil(t, taskErr)
	require.Equal(t, "plugin_not_sent", taskErr.Code)
	require.True(t, taskErr.SkipRetry)
	require.Zero(t, calls.Load(), "a policy rejection must never reach the provider")

	var user model.User
	var token model.Token
	require.NoError(t, model.DB.First(&user, 1).Error)
	require.NoError(t, model.DB.First(&token, 1).Error)
	require.Equal(t, 100000000, user.Quota)
	require.Equal(t, 100000000, token.RemainQuota)

	var task model.Task
	require.NoError(t, model.DB.First(&task).Error)
	require.Equal(t, model.TaskStatus(model.TaskStatusFailure), task.Status)
	require.Zero(t, task.Quota)
	var sub model.TaskPluginSubmission
	require.NoError(t, model.DB.First(&sub, "task_id = ?", task.ID).Error)
	require.Equal(t, "rejected", sub.Phase)

	// The key stays bound to the refused task: repeating it returns that outcome
	// (409, created task failed) rather than a second send, so a policy
	// rejection can never double-charge. A retry needs a fresh key.
	c2, _ := gin.CreateTestContext(httptest.NewRecorder())
	c2.Request = httptest.NewRequest("POST", "/v1/videos", strings.NewReader(`{"model":"happyhorse-1.0-t2v","prompt":"test","seconds":5}`))
	c2.Request.Header.Set("Content-Type", "application/json")
	replay, replayErr := relayPluginTaskSubmitWithExecutor(c2, info, "1001", m, rejected)
	require.Nil(t, replay)
	require.NotNil(t, replayErr)
	require.Equal(t, 409, replayErr.StatusCode)
	require.Zero(t, calls.Load(), "a refused task is never resent")
	require.Equal(t, 100000000, user.Quota)

	// With a fresh idempotency key the corrected executor reaches the provider
	// and is charged once.
	ok := host.Executor{Client: srv.Client(), ValidateURL: func(string) error { return nil }}
	c3, _ := gin.CreateTestContext(httptest.NewRecorder())
	c3.Request = httptest.NewRequest("POST", "/v1/videos", strings.NewReader(`{"model":"happyhorse-1.0-t2v","prompt":"test","seconds":5}`))
	c3.Request.Header.Set("Content-Type", "application/json")
	c3.Request.Header.Set("Idempotency-Key", "second-attempt")
	fresh, freshErr := relayPluginTaskSubmitWithExecutor(c3, info, "1001", m, ok)
	require.Nil(t, freshErr)
	require.NotNil(t, fresh)
	require.EqualValues(t, 1, calls.Load())
	require.NoError(t, model.DB.First(&user, 1).Error)
	require.Equal(t, 100000000-2500, user.Quota)
}
