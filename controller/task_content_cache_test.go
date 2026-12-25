package controller

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
	"time"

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

// eflow: 插件成片本机缓存——首次下载边拉边发、之后从本机发送（Range / HEAD）、
// 任务成功后的预取、上游不支持 Range 时顺序下载。
func TestPluginContentCacheMySQL(t *testing.T) {
	db := testdb.OpenMySQL8(t, &model.Task{}, &model.Channel{}, &model.TaskPlugin{}, &model.TaskPluginControl{}, &model.TaskPluginShadowBinding{}, &model.TaskPluginProductionBinding{}, &model.TaskPluginSourceSnapshot{}, &model.TaskPluginTaskReference{})
	oldDB, oldManager, oldCache := model.DB, management.Default, common.MemoryCacheEnabled
	model.DB = db
	common.MemoryCacheEnabled = false
	t.Cleanup(func() { model.DB, management.Default, common.MemoryCacheEnabled = oldDB, oldManager, oldCache })
	t.Cleanup(service.ConfigureTaskContentCacheForTest(t.TempDir(), 64<<10))

	video := make([]byte, 1_000_003) // 不是分块大小的整数倍，覆盖最后一个短分块
	for i := range video {
		video[i] = byte(i*7 + i/251)
	}
	var rangedHits, plainHits atomic.Int64
	var upstream *httptest.Server
	upstream = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/files/retrieve":
			_, _ = w.Write([]byte(`{"file":{"download_url":"` + upstream.URL + `/oss/` + r.URL.Query().Get("file_id") + `.mp4"},"base_resp":{"status_code":0}}`))
		case "/oss/ranged.mp4", "/oss/prefetch.mp4":
			rangedHits.Add(1)
			time.Sleep(15 * time.Millisecond) // 慢一点，让首个请求走“边下边发”
			w.Header().Set("Content-Type", "video/mp4")
			http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(video))
		case "/oss/plain.mp4": // 不支持 Range：总是 200 整份
			plainHits.Add(1)
			w.Header().Set("Content-Type", "video/mp4")
			w.Header().Set("Content-Length", fmt.Sprint(len(video)))
			_, _ = w.Write(video)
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
	require.NoError(t, management.Default.BindProduction(t.Context(), 35, management.ProductionBindingRequest{Key: "hailuo", Version: h.Identity().Version, Enabled: true}))
	tasks := map[string]*model.Task{}
	for _, fileID := range []string{"ranged", "prefetch", "plain"} {
		task, err := management.Default.CreatePluginTask(t.Context(), model.Task{TaskID: "cache-" + fileID, ChannelId: 35, UserId: 7, Platform: "35", Status: model.TaskStatusSuccess, Properties: model.Properties{OriginModelName: "MiniMax-Hailuo-02", UpstreamModelName: "MiniMax-Hailuo-02"}, PrivateData: model.TaskPrivateData{UpstreamTaskID: "provider-" + fileID, Key: "provider-key"}, Data: []byte(`{"status":"Success","file_id":"` + fileID + `"}`)}, management.TaskVersion{Key: "hailuo", Version: h.Identity().Version, Factory: true})
		require.NoError(t, err)
		tasks[fileID] = task
	}

	engine := gin.New()
	engine.Match([]string{http.MethodGet, http.MethodHead}, "/v1/videos/:task_id/content", func(c *gin.Context) {
		c.Set("id", 7)
		VideoProxy(c)
	})
	site := httptest.NewServer(engine)
	defer site.Close()
	get := func(taskID string, header map[string]string, method ...string) (*http.Response, []byte) {
		m := http.MethodGet
		if len(method) > 0 {
			m = method[0]
		}
		req, err := http.NewRequest(m, site.URL+"/v1/videos/"+taskID+"/content", nil)
		require.NoError(t, err)
		for k, v := range header {
			req.Header.Set(k, v)
		}
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		return resp, body
	}
	waitCached := func(id int64) {
		require.Eventually(t, func() bool { return service.TaskContentCached(id) }, 10*time.Second, 20*time.Millisecond)
	}

	// 1. 首次下载：触发分段并行拉取，边下边发，客户端拿到完整文件与正确长度。
	resp, body := get("cache-ranged", nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, fmt.Sprint(len(video)), resp.Header.Get("Content-Length"))
	assert.True(t, bytes.Equal(video, body), "first download must be complete")
	waitCached(tasks["ranged"].ID)
	assert.Greater(t, rangedHits.Load(), int64(8), "content must be fetched as several byte ranges")

	// 2. 之后从本机发送：不再请求上游；支持 Range 与 HEAD。
	before := rangedHits.Load()
	resp, body = get("cache-ranged", nil)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.True(t, bytes.Equal(video, body))
	resp, body = get("cache-ranged", map[string]string{"Range": "bytes=1000-1999"})
	assert.Equal(t, http.StatusPartialContent, resp.StatusCode)
	assert.Equal(t, video[1000:2000], body)
	resp, _ = get("cache-ranged", nil, http.MethodHead)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, fmt.Sprint(len(video)), resp.Header.Get("Content-Length"))
	assert.Equal(t, "video/mp4", resp.Header.Get("Content-Type"))
	assert.Equal(t, before, rangedHits.Load(), "cached content must not hit the provider again")

	// 3. 任务成功后的预取：下载时已在本机，不再请求上游。
	service.PrefetchTaskContent(tasks["prefetch"])
	waitCached(tasks["prefetch"].ID)
	before = rangedHits.Load()
	resp, body = get("cache-prefetch", nil)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.True(t, bytes.Equal(video, body))
	assert.Equal(t, before, rangedHits.Load())

	// 4. 上游不支持 Range：退回单连接顺序下载，文件仍完整。
	resp, body = get("cache-plain", nil)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.True(t, bytes.Equal(video, body))
	waitCached(tasks["plain"].ID)
	assert.Equal(t, int64(1), plainHits.Load())

	// 5. 关闭缓存时行为与原来一致（直连代下）。
	restore := service.ConfigureTaskContentCacheForTest("", 0)
	before = plainHits.Load()
	resp, body = get("cache-plain", nil)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.True(t, bytes.Equal(video, body))
	assert.Equal(t, before+1, plainHits.Load())
	restore()

	// 6. 渠道 content_host + content_connections=1：下载地址换到镜像源（端口不在 allowed_ports，
	//    靠渠道设置豁免），单连接整份下载（不带 Range），原下载源不再被请求。
	var mirrorHits, mirrorRanged atomic.Int64
	mirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mirrorHits.Add(1)
		if r.Header.Get("Range") != "" {
			mirrorRanged.Add(1)
		}
		if r.URL.Path != "/oss/ranged.mp4" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "video/mp4")
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(video))
	}))
	defer mirror.Close()
	setting := fmt.Sprintf(`{"content_host":%q,"content_connections":1}`, mirror.URL)
	require.NoError(t, db.Model(&model.Channel{}).Where("id = ?", 35).Update("setting", setting).Error)
	mirrored, err := management.Default.CreatePluginTask(t.Context(), model.Task{TaskID: "cache-mirror", ChannelId: 35, UserId: 7, Platform: "35", Status: model.TaskStatusSuccess, Properties: model.Properties{OriginModelName: "MiniMax-Hailuo-02", UpstreamModelName: "MiniMax-Hailuo-02"}, PrivateData: model.TaskPrivateData{UpstreamTaskID: "provider-mirror", Key: "provider-key"}, Data: []byte(`{"status":"Success","file_id":"ranged"}`)}, management.TaskVersion{Key: "hailuo", Version: h.Identity().Version, Factory: true})
	require.NoError(t, err)
	before = rangedHits.Load()
	service.PrefetchTaskContent(mirrored)
	waitCached(mirrored.ID)
	resp, body = get("cache-mirror", nil)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.True(t, bytes.Equal(video, body))
	assert.Equal(t, int64(1), mirrorHits.Load(), "single connection: one whole-file request")
	assert.Equal(t, int64(0), mirrorRanged.Load())
	assert.Equal(t, before, rangedHits.Load(), "the original download host must not be used")
}
