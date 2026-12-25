package router

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"eflow.local/new-api/common"
	"eflow.local/new-api/i18n"
	"eflow.local/new-api/internal/testdb"
	"eflow.local/new-api/model"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 全站性能汇总含私有分组，只给管理员（access token 需 log:read）；
// 公开汇总按访问者分组裁剪，两者响应都不能被中间层缓存（上游 8542c9d64）。
func TestDashboardPerfMetricsRequiresAdminReadAccess(t *testing.T) {
	gin.SetMode(gin.TestMode)
	require.NoError(t, i18n.Init())
	db := testdb.OpenMySQL8(t, &model.User{}, &model.UserAccessToken{}, &model.AuditLog{}, &model.Option{}, &model.PerfMetric{})
	oldDB, oldLogDB, oldRedis := model.DB, model.LOG_DB, common.RedisEnabled
	model.DB, model.LOG_DB, common.RedisEnabled = db, db, false
	t.Cleanup(func() { model.DB, model.LOG_DB, common.RedisEnabled = oldDB, oldLogDB, oldRedis })

	r := newRouteCoverageEngine()
	for _, tc := range []struct {
		name, scope string
		role, want  int
	}{
		{"guest", "", 0, http.StatusUnauthorized},
		{"member", "log:read", common.RoleCommonUser, http.StatusForbidden},
		{"admin-profile", "profile:read", common.RoleAdminUser, http.StatusForbidden},
		{"admin-log", "log:read", common.RoleAdminUser, http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/data/perf-metrics/summary", nil)
			if tc.role != 0 {
				user := model.User{Username: "perf-" + tc.name, Password: "hash", AffCode: "pf" + tc.name, Role: tc.role, Status: common.UserStatusEnabled}
				require.NoError(t, db.Create(&user).Error)
				raw := "nap_" + tc.name + strings.Repeat("0", 43-len(tc.name))
				token := model.UserAccessToken{Name: tc.name, TokenHash: model.AccessTokenFingerprint(raw), TokenHint: "0000"}
				require.NoError(t, token.SetScopes([]string{tc.scope}))
				require.NoError(t, model.CreateUserAccessToken(user.Id, &token, 20))
				req.Header.Set("Authorization", "Bearer "+raw)
			}
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			assert.Equal(t, tc.want, rec.Code, rec.Body.String())
			assert.Contains(t, rec.Header().Get("Cache-Control"), "no-store")
		})
	}

	for _, path := range []string{"/api/pricing", "/api/perf-metrics/summary"} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		assert.Contains(t, rec.Header().Get("Cache-Control"), "no-store", path)
	}
}
