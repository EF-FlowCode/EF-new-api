package middleware

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// 两条路由共用一组全站名额：不同用户合计最多 2 个在跑，第 3 个被拒，结束后名额归还。
func TestGlobalConcurrencyLimitSharedAcrossRoutesAndUsers(t *testing.T) {
	gin.SetMode(gin.TestMode)
	release := make(chan struct{})
	entered := make(chan struct{})
	limit := GlobalConcurrencyLimit("log-export-global", 2)
	handler := func(c *gin.Context) {
		entered <- struct{}{}
		<-release
		c.Status(http.StatusOK)
	}
	engine := gin.New()
	engine.GET("/a", limit, handler)
	engine.GET("/b", limit, handler)
	do := func(path string) *httptest.ResponseRecorder {
		res := httptest.NewRecorder()
		engine.ServeHTTP(res, httptest.NewRequest(http.MethodGet, path, nil))
		return res
	}

	var wg sync.WaitGroup
	codes := make([]int, 2)
	for i, path := range []string{"/a", "/b"} {
		wg.Add(1)
		go func() { defer wg.Done(); codes[i] = do(path).Code }()
		<-entered
	}
	for _, path := range []string{"/a", "/b"} {
		rejected := do(path)
		require.Equal(t, http.StatusTooManyRequests, rejected.Code)
		require.Equal(t, "log-export-global", rejected.Header().Get("X-Eflow-Concurrency-Limit"))
		require.Empty(t, rejected.Body.String())
	}
	close(release)
	wg.Wait()
	require.Equal(t, []int{http.StatusOK, http.StatusOK}, codes)

	// 名额已归还。
	go func() { <-entered }()
	require.Equal(t, http.StatusOK, do("/a").Code)
}

func TestGlobalConcurrencyLimitZeroDisables(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.GET("/", GlobalConcurrencyLimit("off", 0), func(c *gin.Context) { c.Status(http.StatusOK) })
	res := httptest.NewRecorder()
	engine.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/", nil))
	require.Equal(t, http.StatusOK, res.Code)
}
