package middleware

import (
	"net/http/httptest"
	"strings"
	"testing"

	"eflow.local/new-api/common"
	"eflow.local/new-api/internal/testdb"
	"eflow.local/new-api/model"
	"eflow.local/new-api/plugins"
	management "eflow.local/new-api/service/taskplugin"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// eflow: entries on a channel whose bound source cannot run on this node
// answer 503 with a specific message; status queries of tasks already
// accepted there still resolve.
func TestTaskEntriesStaleBinding(t *testing.T) {
	db := testdb.OpenMySQL8(t, &model.Channel{}, &model.Ability{}, &model.TaskPlugin{}, &model.TaskPluginControl{}, &model.TaskPluginShadowBinding{}, &model.TaskPluginProductionBinding{}, &model.TaskPluginSourceSnapshot{})
	oldDB, oldManager, oldCache := model.DB, management.Default, common.MemoryCacheEnabled
	t.Cleanup(func() { model.DB, management.Default, common.MemoryCacheEnabled = oldDB, oldManager, oldCache })
	model.DB = db
	common.MemoryCacheEnabled = false
	source, err := plugins.Source("doubao")
	require.NoError(t, err)
	store := model.SQLTaskPluginStore{DB: func() *gorm.DB { return db }}
	require.NoError(t, db.Create(&model.TaskPluginControl{Id: 1, Revision: 1, Enabled: true, FactoryEnabled: true, DisabledFactory: "[]"}).Error)
	ch := model.Channel{Id: 901, Type: 54, Key: "test-only", Status: common.ChannelStatusEnabled, Models: "doubao-seedance-1-0-lite-t2v", Group: "default"}
	require.NoError(t, db.Create(&ch).Error)
	require.NoError(t, ch.AddAbilities(db))
	require.NoError(t, management.NewManager(store, map[string]string{"doubao": source}).BindProduction(t.Context(), 901, management.ProductionBindingRequest{Key: "doubao", Version: "1.0.3-eflow.1", Enabled: true}))
	// The bound source is lost from storage and this binary embeds another.
	require.NoError(t, db.Where("1 = 1").Delete(&model.TaskPluginSourceSnapshot{}).Error)
	m := management.NewManager(store, map[string]string{"doubao": source + "\n"})
	require.NoError(t, m.Refresh(t.Context()))
	require.Len(t, m.Status().StaleBindings, 1)
	management.Default = m

	for _, entry := range []struct {
		route, path, body string
		pin               gin.HandlerFunc
	}{
		{"/v1/tasks/:key", "/v1/tasks/doubao", `{"model":"doubao-seedance-1-0-lite-t2v","prompt":"hi"}`, PinGenericTask()},
		{"/doubao/api/v3/contents/generations/tasks", "/doubao/api/v3/contents/generations/tasks", `{"model":"doubao-seedance-1-0-lite-t2v","content":[{"type":"text","text":"hi"}]}`, PinNativeTask()},
		{"/v1/responses", "/v1/responses", `{"model":"doubao-seedance-1-0-lite-t2v","input":"hi"}`, PinTaskPublicProtocol()},
	} {
		t.Run(entry.path, func(t *testing.T) {
			r := gin.New()
			r.POST(entry.route, entry.pin, func(c *gin.Context) { c.Status(204) })
			req := httptest.NewRequest("POST", entry.path, strings.NewReader(entry.body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			require.Equal(t, 503, rec.Code, rec.Body.String())
			require.Contains(t, rec.Body.String(), management.BindingStaleMessage)
		})
	}

	r := gin.New()
	r.GET("/doubao/api/v3/contents/generations/tasks/:task_id", PinNativeTask(), func(c *gin.Context) {
		value, query := c.Get(management.NativeQueryContextKey)
		require.True(t, query)
		require.Equal(t, []string{"public-task-1"}, value.(*management.NativeRequest).TaskIDs)
		c.Status(204)
	})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest("GET", "/doubao/api/v3/contents/generations/tasks/public-task-1", nil))
	require.Equal(t, 204, rec.Code, rec.Body.String())
}
