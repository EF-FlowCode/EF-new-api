package controller

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"eflow.local/new-api/common"
	"eflow.local/new-api/internal/testdb"
	"eflow.local/new-api/model"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestChannelHeaderOverrideChanged(t *testing.T) {
	ptr := func(value string) *string { return &value }
	tests := []struct {
		name      string
		origin    *string
		requested *string
		want      bool
	}{
		{name: "not sent", origin: ptr(`{"A":"1"}`), requested: nil, want: false},
		{name: "same value", origin: ptr(`{"A":"1"}`), requested: ptr(`{"A":"1"}`), want: false},
		{name: "same value with padding", origin: ptr(`{"A":"1"}`), requested: ptr(" {\"A\":\"1\"}\n"), want: false},
		{name: "empty over unset", origin: nil, requested: ptr(""), want: false},
		{name: "set over unset", origin: nil, requested: ptr(`{"A":"1"}`), want: true},
		{name: "cleared", origin: ptr(`{"A":"1"}`), requested: ptr(""), want: true},
		{name: "different value", origin: ptr(`{"A":"1"}`), requested: ptr(`{"A":"2"}`), want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, channelHeaderOverrideChanged(tt.origin, tt.requested))
		})
	}
}

// 浏览器会话与旧令牌不受范围限制，按标签改地址和请求头覆盖的行为保持不变。
func TestEditTagChannelsSessionAndLegacyTokenUnrestrictedMySQL(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := testdb.OpenMySQL8(t, &model.Channel{}, &model.Ability{})
	oldDB, oldCache := model.DB, common.MemoryCacheEnabled
	model.DB = db
	common.MemoryCacheEnabled = false
	t.Cleanup(func() { model.DB, common.MemoryCacheEnabled = oldDB, oldCache })

	baseURL := "https://upstream.example"
	tag := "vendor"
	channel := model.Channel{Name: "a", Type: 1, Key: "sk-a", BaseURL: &baseURL, Group: "default", Models: "gpt-x", Status: 1, Tag: &tag}
	require.NoError(t, db.Create(&channel).Error)

	edit := func(body string, prepare func(*gin.Context)) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPut, "/api/channel/tag", strings.NewReader(body))
		c.Request.Header.Set("Content-Type", "application/json")
		c.Set("role", common.RoleRootUser)
		prepare(c)
		EditTagChannels(c)
		return w
	}
	storedBaseURL := func() string {
		var stored model.Channel
		require.NoError(t, db.First(&stored, channel.Id).Error)
		return stored.GetBaseURL()
	}

	session := edit(`{"tag":"vendor","base_url":"https://session.example","header_override":"{\"X-Trace\":\"1\"}"}`, func(*gin.Context) {})
	require.Equal(t, http.StatusOK, session.Code, session.Body.String())
	require.Contains(t, session.Body.String(), `"success":true`)
	require.Equal(t, "https://session.example", storedBaseURL())

	legacy := edit(`{"tag":"vendor","base_url":"https://legacy.example"}`, func(c *gin.Context) {
		c.Set("use_access_token", true)
		c.Set("access_token_legacy", true)
	})
	require.Equal(t, http.StatusOK, legacy.Code, legacy.Body.String())
	require.Contains(t, legacy.Body.String(), `"success":true`)
	require.Equal(t, "https://legacy.example", storedBaseURL())

	scoped := edit(`{"tag":"vendor","base_url":"https://scoped.example"}`, func(c *gin.Context) {
		c.Set("use_access_token", true)
		c.Set("access_token_scopes", []string{"channel:write"})
	})
	require.Equal(t, http.StatusForbidden, scoped.Code, scoped.Body.String())
	require.Contains(t, scoped.Body.String(), "ACCESS_TOKEN_SCOPE_DENIED")
	require.Equal(t, "https://legacy.example", storedBaseURL())
}
