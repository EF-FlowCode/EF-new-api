package controller

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"

	"eflow.local/new-api/common"
	"eflow.local/new-api/internal/testconfig"
	"eflow.local/new-api/internal/testdb"
	"eflow.local/new-api/model"
	"eflow.local/new-api/plugins"
	host "eflow.local/new-api/relay/channel/task/jsplugin"
	"eflow.local/new-api/service"
	management "eflow.local/new-api/service/taskplugin"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestPluginVertexStoredContentMySQL(t *testing.T) {
	db := testdb.OpenMySQL8(t, &model.Task{}, &model.Channel{}, &model.TaskPlugin{}, &model.TaskPluginControl{}, &model.TaskPluginShadowBinding{}, &model.TaskPluginProductionBinding{}, &model.TaskPluginSourceSnapshot{}, &model.TaskPluginTaskReference{})
	oldDB, oldManager, oldCache := model.DB, management.Default, common.MemoryCacheEnabled
	model.DB = db
	common.MemoryCacheEnabled = false
	t.Cleanup(func() { model.DB, management.Default, common.MemoryCacheEnabled = oldDB, oldManager, oldCache })
	source, err := plugins.Source("vertex-ai")
	require.NoError(t, err)
	h, err := host.Compile(source)
	require.NoError(t, err)
	require.NoError(t, db.Create(&model.Channel{Id: 41, Type: 41}).Error)
	require.NoError(t, db.Create(&model.TaskPluginControl{Id: 1, Revision: 1, Enabled: true, FactoryEnabled: true, DisabledFactory: "[]"}).Error)
	management.Default = management.NewManager(model.SQLTaskPluginStore{DB: func() *gorm.DB { return db }}, map[string]string{"vertex-ai": source})
	require.NoError(t, management.Default.BindProduction(t.Context(), 41, management.ProductionBindingRequest{Key: "vertex-ai", Version: h.Identity().Version, Factory: true, Enabled: true}))
	task, err := management.Default.CreatePluginTask(t.Context(), model.Task{TaskID: "public-video", ChannelId: 41, UserId: 7, Platform: "41", Status: model.TaskStatusSuccess, Properties: model.Properties{OriginModelName: h.Meta().Models[0], UpstreamModelName: h.Meta().Models[0]}, PrivateData: model.TaskPrivateData{UpstreamTaskID: base64.RawURLEncoding.EncodeToString([]byte("projects/p/locations/l/publishers/google/models/m/operations/id"))}, Data: []byte(`{"response":{"videos":[{"bytesBase64Encoded":"dmlkZW8=","mimeType":"video/mp4"}]}}`)}, management.TaskVersion{Key: "vertex-ai", Version: h.Identity().Version, Factory: true})
	require.NoError(t, err)
	request := func(user int) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("GET", "/v1/videos/public-video/content", nil)
		c.Set("id", user)
		c.Params = gin.Params{{Key: "task_id", Value: task.TaskID}}
		VideoProxy(c)
		return w
	}
	w := request(7)
	require.Equal(t, 200, w.Code, w.Body.String())
	require.Equal(t, "video", w.Body.String())
	require.Equal(t, "private, no-store", w.Header().Get("Cache-Control"))
	require.Equal(t, "video/mp4", w.Header().Get("Content-Type"))
	require.Equal(t, "nosniff", w.Header().Get("X-Content-Type-Options"))
	require.Equal(t, "sandbox", w.Header().Get("Content-Security-Policy"))
	require.Equal(t, 404, request(8).Code)
	require.NoError(t, db.Model(&model.TaskPluginControl{}).Where("id = 1").Update("enabled", false).Error)
	w = request(7)
	require.Equal(t, 503, w.Code)
	require.NotEqual(t, "video", w.Body.String())
}

// hailuo looks the MiniMax download link up with utils.fetch; the signed OSS
// link then gets a plain GET without the channel key, even for HEAD clients,
// which receive the headers only.
func TestPluginHailuoContentFollowsRetrieveLinkMySQL(t *testing.T) {
	db := testdb.OpenMySQL8(t, &model.Task{}, &model.Channel{}, &model.TaskPlugin{}, &model.TaskPluginControl{}, &model.TaskPluginShadowBinding{}, &model.TaskPluginProductionBinding{}, &model.TaskPluginSourceSnapshot{}, &model.TaskPluginTaskReference{})
	oldDB, oldManager, oldCache := model.DB, management.Default, common.MemoryCacheEnabled
	model.DB = db
	common.MemoryCacheEnabled = false
	t.Cleanup(func() { model.DB, management.Default, common.MemoryCacheEnabled = oldDB, oldManager, oldCache })
	var mu sync.Mutex
	var ossRequests []string
	var upstream *httptest.Server
	upstream = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/files/retrieve":
			assert.Equal(t, "Bearer provider-key", r.Header.Get("Authorization"))
			if r.URL.Query().Get("file_id") == "login-fail" {
				_, _ = w.Write([]byte(`{"base_resp":{"status_code":1004,"status_msg":"login fail"}}`))
				return
			}
			_, _ = w.Write([]byte(`{"file":{"download_url":"` + upstream.URL + `/oss/video.mp4?Expires=1&Signature=sig"},"base_resp":{"status_code":0}}`))
		case "/oss/video.mp4":
			mu.Lock()
			ossRequests = append(ossRequests, r.Method+" authorization="+r.Header.Get("Authorization"))
			mu.Unlock()
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write([]byte("mp4!video!"))
		default:
			t.Errorf("unexpected upstream request %s", r.URL.Path)
		}
	}))
	defer upstream.Close()
	u, err := url.Parse(upstream.URL)
	require.NoError(t, err)
	testconfig.Set(t, "fetch_setting", map[string]string{"enable_ssrf_protection": "true", "allow_private_ip": "true", "ip_filter_mode": "true", "ip_list": `["127.0.0.1/32"]`, "allowed_ports": fmt.Sprintf(`[%q]`, u.Port())})
	service.InitHttpClient()

	source, err := plugins.Source("hailuo")
	require.NoError(t, err)
	h, err := host.Compile(source)
	require.NoError(t, err)
	baseURL := upstream.URL
	require.NoError(t, db.Create(&model.Channel{Id: 35, Type: 35, BaseURL: &baseURL}).Error)
	require.NoError(t, db.Create(&model.TaskPluginControl{Id: 1, Revision: 1, Enabled: true, FactoryEnabled: true, DisabledFactory: "[]"}).Error)
	management.Default = management.NewManager(model.SQLTaskPluginStore{DB: func() *gorm.DB { return db }}, map[string]string{"hailuo": source})
	require.NoError(t, management.Default.BindProduction(t.Context(), 35, management.ProductionBindingRequest{Key: "hailuo", Version: h.Identity().Version, Factory: true, Enabled: true}))
	for taskID, fileID := range map[string]string{"hailuo-video": "file-1", "hailuo-login-fail": "login-fail"} {
		_, err = management.Default.CreatePluginTask(t.Context(), model.Task{TaskID: taskID, ChannelId: 35, UserId: 7, Platform: "35", Status: model.TaskStatusSuccess, Properties: model.Properties{OriginModelName: "MiniMax-Hailuo-02", UpstreamModelName: "MiniMax-Hailuo-02"}, PrivateData: model.TaskPrivateData{UpstreamTaskID: "provider-" + fileID, Key: "provider-key"}, Data: []byte(`{"status":"Success","file_id":"` + fileID + `"}`)}, management.TaskVersion{Key: "hailuo", Version: h.Identity().Version, Factory: true})
		require.NoError(t, err)
	}
	request := func(method, taskID string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(method, "/v1/videos/"+taskID+"/content", nil)
		c.Set("id", 7)
		c.Params = gin.Params{{Key: "task_id", Value: taskID}}
		VideoProxy(c)
		return w
	}

	got := request(http.MethodGet, "hailuo-video")
	require.Equal(t, http.StatusOK, got.Code, got.Body.String())
	assert.Equal(t, "mp4!video!", got.Body.String())
	assert.Equal(t, "video/mp4", got.Header().Get("Content-Type"))
	assert.Equal(t, "nosniff", got.Header().Get("X-Content-Type-Options"))
	assert.Equal(t, "sandbox", got.Header().Get("Content-Security-Policy"))
	assert.Empty(t, got.Header().Get("Content-Disposition"))

	head := request(http.MethodHead, "hailuo-video")
	assert.Equal(t, http.StatusOK, head.Code)
	assert.Empty(t, head.Body.String())
	assert.Equal(t, "video/mp4", head.Header().Get("Content-Type"))

	failed := request(http.MethodGet, "hailuo-login-fail")
	assert.Equal(t, http.StatusBadGateway, failed.Code)
	assert.Contains(t, failed.Body.String(), "plugin_content_failed")
	assert.NotContains(t, failed.Body.String(), "provider-key")

	mu.Lock()
	defer mu.Unlock()
	assert.Equal(t, []string{"GET authorization=", "GET authorization="}, ossRequests)
}
