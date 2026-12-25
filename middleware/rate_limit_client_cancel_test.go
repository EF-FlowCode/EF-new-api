package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"eflow.local/new-api/common"
	"eflow.local/new-api/types"
	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	"github.com/go-redis/redis/v8"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 客户端已取消请求导致 Redis 限流检查失败时回 499；超时等其它失败仍按失败关闭回 500
// （移植上游 5911c8cca）。
func TestRedisWindowRateLimiterRequestContextErrors(t *testing.T) {
	gin.SetMode(gin.TestMode)
	server := miniredis.RunT(t)
	previous := common.RDB
	common.RDB = redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = common.RDB.Close(); common.RDB = previous })

	canceled := func() context.Context {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		return ctx
	}
	expired := func() context.Context {
		ctx, cancel := context.WithDeadline(context.Background(), time.Unix(0, 0))
		cancel()
		return ctx
	}
	for _, tc := range []struct {
		name       string
		ctx        func() context.Context
		wantStatus int
	}{
		{name: "client canceled", ctx: canceled, wantStatus: types.StatusClientClosedRequest},
		{name: "deadline exceeded", ctx: expired, wantStatus: http.StatusInternalServerError},
		{name: "live request", ctx: context.Background, wantStatus: http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			c.Request = httptest.NewRequestWithContext(tc.ctx(), http.MethodGet, "/", nil)
			redisWindowRateLimiter(c, 5, 30, "rateLimit:test:ctx:"+tc.name)
			c.Writer.WriteHeaderNow()
			assert.Equal(t, tc.wantStatus, recorder.Code)
			assert.Equal(t, tc.wantStatus != http.StatusOK, c.IsAborted())
		})
	}

	t.Run("model rpm client canceled", func(t *testing.T) {
		assert.True(t, requestCanceledByClient(func() *gin.Context {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequestWithContext(canceled(), http.MethodGet, "/", nil)
			return c
		}(), context.Canceled))
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequestWithContext(expired(), http.MethodGet, "/", nil)
		require.False(t, requestCanceledByClient(c, context.DeadlineExceeded))
		require.False(t, requestCanceledByClient(c, context.Canceled), "请求上下文不是取消就不算客户端断开")
	})
}
