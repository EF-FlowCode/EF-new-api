package controller

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"eflow.local/new-api/common"
	"eflow.local/new-api/constant"
	"eflow.local/new-api/internal/testconfig"
	"eflow.local/new-api/internal/testdb"
	"eflow.local/new-api/model"
	"eflow.local/new-api/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestVideoProxyDataURLRestrictsContentType(t *testing.T) {
	gin.SetMode(gin.TestMode)
	payload := base64.StdEncoding.EncodeToString([]byte("<script>alert(1)</script>"))
	tests := []struct {
		name       string
		dataURL    string
		wantType   string
		attachment bool
	}{
		{name: "video", dataURL: "data:video/mp4;base64," + payload, wantType: "video/mp4"},
		{name: "default type", dataURL: "data:;base64," + payload, wantType: "video/mp4"},
		{name: "html", dataURL: "data:text/html;base64," + payload, wantType: "application/octet-stream", attachment: true},
		{name: "xhtml", dataURL: "data:application/xhtml+xml;base64," + payload, wantType: "application/octet-stream", attachment: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodGet, "/v1/videos/task/content", nil)

			require.NoError(t, writeVideoDataURL(c, tt.dataURL))

			require.Equal(t, http.StatusOK, w.Code)
			require.Equal(t, "<script>alert(1)</script>", w.Body.String())
			require.Equal(t, tt.wantType, w.Header().Get("Content-Type"))
			if tt.attachment {
				require.Equal(t, "attachment", w.Header().Get("Content-Disposition"))
			} else {
				require.Empty(t, w.Header().Get("Content-Disposition"))
			}
			require.Equal(t, "nosniff", w.Header().Get("X-Content-Type-Options"))
			require.Equal(t, "sandbox", w.Header().Get("Content-Security-Policy"))
			require.Equal(t, "private, max-age=86400", w.Header().Get("Cache-Control"))
		})
	}
}

func TestVideoProxyFiltersUpstreamHeadersMySQL(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := testdb.OpenMySQL8(t, &model.Task{}, &model.Channel{})
	oldDB, oldCache := model.DB, common.MemoryCacheEnabled
	model.DB = db
	common.MemoryCacheEnabled = false
	t.Cleanup(func() { model.DB, common.MemoryCacheEnabled = oldDB, oldCache })

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Set-Cookie", "session=evil; Path=/")
		w.Header().Set("Cache-Control", "public, max-age=31536000")
		w.Header().Set("X-Upstream-Internal", "10.0.0.8")
		w.Header().Set("ETag", `"abc"`)
		switch r.URL.Path {
		case "/video.mp4":
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write([]byte("mp4!video!"))
		case "/page.html":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte("<script>alert(1)</script>"))
		default:
			t.Errorf("unexpected upstream request %s", r.URL.Path)
		}
	}))
	defer upstream.Close()
	u, err := url.Parse(upstream.URL)
	require.NoError(t, err)
	testconfig.Set(t, "fetch_setting", map[string]string{"enable_ssrf_protection": "true", "allow_private_ip": "true", "ip_filter_mode": "true", "ip_list": `["127.0.0.1/32"]`, "allowed_ports": fmt.Sprintf(`[%q]`, u.Port())})
	service.InitHttpClient()

	require.NoError(t, db.Create(&model.Channel{Id: 50, Type: constant.ChannelTypeKling}).Error)
	for taskID, resultURL := range map[string]string{
		"plain-video":   upstream.URL + "/video.mp4",
		"plain-html":    upstream.URL + "/page.html",
		"plain-blocked": "http://127.0.0.1:1/video.mp4",
	} {
		require.NoError(t, db.Create(&model.Task{
			TaskID: taskID, ChannelId: 50, UserId: 7, Platform: "50", Status: model.TaskStatusSuccess,
			PrivateData: model.TaskPrivateData{ResultURL: resultURL},
		}).Error)
	}
	request := func(taskID string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/v1/videos/"+taskID+"/content", nil)
		c.Set("id", 7)
		c.Params = gin.Params{{Key: "task_id", Value: taskID}}
		VideoProxy(c)
		return w
	}

	video := request("plain-video")
	require.Equal(t, http.StatusOK, video.Code, video.Body.String())
	require.Equal(t, "mp4!video!", video.Body.String())
	require.Equal(t, "video/mp4", video.Header().Get("Content-Type"))
	require.Equal(t, `"abc"`, video.Header().Get("ETag"))
	require.Equal(t, "10", video.Header().Get("Content-Length"))
	require.Equal(t, "private, max-age=86400", video.Header().Get("Cache-Control"))
	require.Equal(t, "nosniff", video.Header().Get("X-Content-Type-Options"))
	require.Equal(t, "sandbox", video.Header().Get("Content-Security-Policy"))
	require.Empty(t, video.Header().Values("Set-Cookie"))
	require.Empty(t, video.Header().Get("X-Upstream-Internal"))
	require.Empty(t, video.Header().Get("Content-Disposition"))

	page := request("plain-html")
	require.Equal(t, http.StatusOK, page.Code, page.Body.String())
	require.Equal(t, "application/octet-stream", page.Header().Get("Content-Type"))
	require.Equal(t, "attachment", page.Header().Get("Content-Disposition"))
	require.Equal(t, "nosniff", page.Header().Get("X-Content-Type-Options"))
	require.Equal(t, "sandbox", page.Header().Get("Content-Security-Policy"))
	require.Empty(t, page.Header().Values("Set-Cookie"))

	blocked := request("plain-blocked")
	require.Equal(t, http.StatusForbidden, blocked.Code)
	require.Contains(t, blocked.Body.String(), "Video URL is not allowed")
	require.NotContains(t, blocked.Body.String(), "127.0.0.1")
	require.NotContains(t, blocked.Body.String(), "request blocked")
}
