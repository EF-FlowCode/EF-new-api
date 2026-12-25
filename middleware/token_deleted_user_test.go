package middleware

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"eflow.local/new-api/common"
	"eflow.local/new-api/i18n"
	"eflow.local/new-api/internal/testdb"
	"eflow.local/new-api/model"
	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	"github.com/go-redis/redis/v8"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 注销账号是软删除、API key 留在库里：这些 key 要按无效令牌返回 401，
// 不能当成数据库错误返回 500（会误触 5xx 告警）。Redis 里已有该用户缓存时同样如此。
func TestTokenAuthRejectsKeysOfDeletedUser(t *testing.T) {
	gin.SetMode(gin.TestMode)
	require.NoError(t, i18n.Init())
	for _, redisEnabled := range []bool{false, true} {
		t.Run(fmt.Sprintf("redis=%t", redisEnabled), func(t *testing.T) {
			db := testdb.OpenMySQL8(t, &model.User{}, &model.Token{}, &model.UserAccessToken{})
			previousDB, previousRedis, previousRDB := model.DB, common.RedisEnabled, common.RDB
			model.DB, common.RedisEnabled = db, false
			if redisEnabled {
				server := miniredis.RunT(t)
				client := redis.NewClient(&redis.Options{Addr: server.Addr(), MaxRetries: -1})
				t.Cleanup(func() { _ = client.Close() })
				common.RDB, common.RedisEnabled = client, true
			}
			t.Cleanup(func() { model.DB, common.RedisEnabled, common.RDB = previousDB, previousRedis, previousRDB })

			user := model.User{Username: "deleted-key-owner", Password: "password-hash", AffCode: "delkey" + fmt.Sprint(redisEnabled),
				Status: common.UserStatusEnabled}
			require.NoError(t, db.Create(&user).Error)
			key := "deletedownerkey0123456789abcdefghijklmnopqrstuvwx"
			require.NoError(t, db.Create(&model.Token{UserId: user.Id, Key: key, Name: "owner key",
				Status: common.TokenStatusEnabled, ExpiredTime: -1, UnlimitedQuota: true}).Error)

			engine := gin.New()
			engine.GET("/v1/chat/completions", TokenAuth(), func(c *gin.Context) { c.Status(http.StatusOK) })
			engine.GET("/api/usage/token", TokenAuthReadOnly(), func(c *gin.Context) { c.Status(http.StatusOK) })
			call := func(path string) *httptest.ResponseRecorder {
				req := httptest.NewRequest(http.MethodGet, path, nil)
				req.Header.Set("Authorization", "Bearer sk-"+key)
				rec := httptest.NewRecorder()
				engine.ServeHTTP(rec, req)
				return rec
			}
			paths := []string{"/v1/chat/completions", "/api/usage/token"}
			for _, path := range paths {
				require.Equal(t, http.StatusOK, call(path).Code, path)
			}

			require.NoError(t, model.DeleteUserById(user.Id))
			for _, path := range paths {
				rec := call(path)
				assert.Equal(t, http.StatusUnauthorized, rec.Code, path)
				assert.Contains(t, rec.Body.String(), i18n.Translate(i18n.DefaultLang, i18n.MsgTokenInvalid), path)
			}
		})
	}
}
