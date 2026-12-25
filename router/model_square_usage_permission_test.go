package router

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"eflow.local/new-api/common"
	"eflow.local/new-api/i18n"
	"eflow.local/new-api/internal/testdb"
	"eflow.local/new-api/model"

	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// eflow: /api/models/square_usage 返回全站各模型的绝对请求数与 token，上游挂 AdminAuth，
// eflow 收紧到 RootAuth：普通管理员和普通用户都被拒，只有 Root 能读。
func TestModelSquareUsageOnlyRoot(t *testing.T) {
	gin.SetMode(gin.TestMode)
	require.NoError(t, i18n.Init())
	db := testdb.OpenMySQL8(t, &model.User{}, &model.Channel{}, &model.Ability{}, &model.Model{}, &model.Vendor{}, &model.QuotaData{})
	oldDB, oldLogDB := model.DB, model.LOG_DB
	oldRedis := common.RedisEnabled
	model.DB, model.LOG_DB = db, db
	common.RedisEnabled = false
	t.Cleanup(func() {
		model.DB, model.LOG_DB = oldDB, oldLogDB
		common.RedisEnabled = oldRedis
		model.InvalidatePricingCache()
	})
	model.InvalidatePricingCache()

	users := map[string]*model.User{
		"alice": {Username: "sq-alice", Role: common.RoleCommonUser, AffCode: "sq-alice"},
		"admin": {Username: "sq-admin", Role: common.RoleAdminUser, AffCode: "sq-admin"},
		"root":  {Username: "sq-root", Role: common.RoleRootUser, AffCode: "sq-root"},
	}
	for _, u := range users {
		u.Status = common.UserStatusEnabled
		require.NoError(t, db.Create(u).Error)
	}

	r := gin.New()
	r.Use(sessions.Sessions("session", cookie.NewStore([]byte("model-square-usage-test"))))
	r.GET("/test-login/:id", func(c *gin.Context) {
		id, _ := strconv.Atoi(c.Param("id"))
		session := sessions.Default(c)
		session.Set("id", id)
		require.NoError(t, session.Save())
	})
	SetApiRouter(r)

	get := func(u *model.User) *httptest.ResponseRecorder {
		login := httptest.NewRecorder()
		r.ServeHTTP(login, httptest.NewRequest(http.MethodGet, "/test-login/"+strconv.Itoa(u.Id), nil))
		cookies := login.Result().Cookies()
		require.NotEmpty(t, cookies)
		req := httptest.NewRequest(http.MethodGet, "/api/models/square_usage?days=7", nil)
		req.AddCookie(cookies[0])
		req.Header.Set("New-Api-User", strconv.Itoa(u.Id))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}

	for _, name := range []string{"alice", "admin"} {
		w := get(users[name])
		require.NotContains(t, w.Body.String(), `"success":true`, name)
	}
	w := get(users["root"])
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.Contains(t, w.Body.String(), `"success":true`)
}
