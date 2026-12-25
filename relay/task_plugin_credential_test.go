package relay

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"eflow.local/new-api/constant"
	"eflow.local/new-api/model"
	"eflow.local/new-api/plugins"
	host "eflow.local/new-api/relay/channel/task/jsplugin"
	relaycommon "eflow.local/new-api/relay/common"
	management "eflow.local/new-api/service/taskplugin"
	"eflow.local/new-api/setting/ratio_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// eflow: a pending Vertex submission keeps neither the service account key
// nor the OAuth access token (authHeader) or auth in its durable evidence; the
// submit request's own recovery still parses with what it sent.
func TestVertexPluginSubmissionEvidenceHasNoCredentialsMySQL(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusInternalServerError} {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			source, err := plugins.Source("vertex-ai")
			require.NoError(t, err)
			h, err := host.Compile(source)
			require.NoError(t, err)
			channelID := 41
			m := durableTestManager(t, "vertex-ai", source, channelID)
			require.NoError(t, m.BindProduction(t.Context(), channelID, management.ProductionBindingRequest{Key: "vertex-ai", Version: h.Identity().Version, Enabled: true}))
			name := h.Meta().Models[0]
			old := ratio_setting.ModelPrice2JSONString()
			t.Cleanup(func() { require.NoError(t, ratio_setting.UpdateModelPriceByJSONString(old)) })
			require.NoError(t, ratio_setting.UpdateModelPriceByJSONString(`{"`+name+`":0.001}`))
			var calls atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				require.Equal(t, "Bearer vertex-access-token", r.Header.Get("Authorization"))
				w.WriteHeader(status)
				_, _ = io.WriteString(w, `{"name":"projects/secret-project/locations/global/publishers/google/models/`+name+`/operations/op-1"}`)
			}))
			defer srv.Close()
			authCalls := 0
			auth := func(_ context.Context, _ int, base, _, _ string, _ host.Executor) (management.TaskQueryEnvironment, error) {
				authCalls++
				return management.TaskQueryEnvironment{BaseURL: base, AuthHeader: "Bearer vertex-access-token", Auth: map[string]any{"projectId": "secret-project"}, UserSetting: map[string]any{}}, nil
			}
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest("POST", "/v1/videos", strings.NewReader(`{"model":"`+name+`","prompt":"a cat","duration":5}`))
			c.Request.Header.Set("Content-Type", "application/json")
			info := &relaycommon.RelayInfo{UserId: 1, TokenId: 1, OriginModelName: name, UsingGroup: "default", ChannelMeta: &relaycommon.ChannelMeta{ChannelId: channelID, ChannelType: constant.ChannelTypeVertexAi, ChannelBaseUrl: srv.URL, ApiKey: `{"project_id":"secret-project","private_key":"service-account-key"}`}}
			_, taskErr := relayPluginTaskSubmitWithAuth(c, info, constant.TaskPlatform(strconv.Itoa(constant.ChannelTypeVertexAi)), m, host.Executor{Client: srv.Client(), ValidateURL: func(string) error { return nil }}, auth)
			require.EqualValues(t, 1, calls.Load())
			require.Equal(t, 1, authCalls, "no second token exchange")
			var task model.Task
			require.NoError(t, model.DB.First(&task).Error)
			sub, err := model.GetPluginSubmission(t.Context(), task.ID)
			require.NoError(t, err)
			if status == http.StatusOK {
				require.Nil(t, taskErr)
				require.EqualValues(t, model.TaskStatusSubmitted, task.Status, "parsed with the credentials it sent")
				require.Equal(t, "accepted", sub.Phase)
				require.Empty(t, sub.ParseInput)
				return
			}
			require.NotNil(t, taskErr)
			require.EqualValues(t, model.TaskStatusSubmitUnknown, task.Status)
			require.NotEmpty(t, sub.ParseInput)
			for _, secret := range []string{"vertex-access-token", "Bearer", "service-account-key", "secret-project", `"authHeader"`, `"auth":`, `"apiKey":`} {
				require.NotContains(t, sub.ParseInput, secret)
			}
			require.Contains(t, sub.ParseInput, `"apiKeyRef"`)
			require.Contains(t, sub.ParseInput, `"authRef":{"channel":41,"type":41}`)
		})
	}
}
