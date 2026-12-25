package relay

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"eflow.local/new-api/constant"
	"eflow.local/new-api/model"
	"eflow.local/new-api/plugins"
	host "eflow.local/new-api/relay/channel/task/jsplugin"
	relaycommon "eflow.local/new-api/relay/common"
	"eflow.local/new-api/service"
	management "eflow.local/new-api/service/taskplugin"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// eflow: a production binding whose bound source is neither stored nor
// embedded (this store keeps no source table) rejects new submissions with a
// specific code, before any provider call.
func TestPluginSubmitStaleBindingRejected(t *testing.T) {
	source, err := plugins.Source("doubao")
	require.NoError(t, err)
	store := &submitPluginStore{state: model.TaskPluginSnapshot{Revision: 1, Enabled: true, FactoryEnabled: true}}
	h, err := host.Compile(source)
	require.NoError(t, err)
	require.NoError(t, management.NewManager(store, map[string]string{"doubao": source}).BindProduction(t.Context(), 901, management.ProductionBindingRequest{Key: "doubao", Version: h.Identity().Version, Enabled: true}))
	m := management.NewManager(store, map[string]string{"doubao": source + "\n"})
	require.NoError(t, m.Refresh(t.Context()))

	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { calls.Add(1) }))
	defer srv.Close()
	name := h.Meta().Models[0]
	body, _ := json.Marshal(map[string]any{"model": name, "prompt": "a cat", "duration": 5})
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("POST", "/v1/videos", bytes.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	info := &relaycommon.RelayInfo{UserId: 1, OriginModelName: name, UsingGroup: "default", ChannelMeta: &relaycommon.ChannelMeta{ChannelId: 901, ChannelType: constant.ChannelTypeDoubaoVideo, ChannelBaseUrl: srv.URL, ApiKey: "test-key"}, Billing: &service.BillingSession{}}
	executor := host.Executor{Client: srv.Client(), ValidateURL: func(string) error { return nil }}
	auth := func(_ context.Context, _ int, base, _, _ string, _ host.Executor) (management.TaskQueryEnvironment, error) {
		return management.TaskQueryEnvironment{BaseURL: base}, nil
	}
	result, taskErr := relayPluginTaskSubmitWithAuth(c, info, constant.TaskPlatform("54"), m, executor, auth)
	require.Nil(t, result)
	require.NotNil(t, taskErr)
	require.Equal(t, "plugin_binding_stale", taskErr.Code)
	require.Equal(t, http.StatusServiceUnavailable, taskErr.StatusCode)
	require.Equal(t, management.BindingStaleMessage, taskErr.Message)
	require.True(t, taskErr.SkipRetry)
	require.Zero(t, calls.Load(), "nothing is sent upstream")
}
