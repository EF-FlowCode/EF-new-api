package middleware

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"eflow.local/new-api/common"
	"eflow.local/new-api/logger"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func newRecoveryTestServer(handler gin.HandlerFunc) *gin.Engine {
	gin.SetMode(gin.TestMode)
	server := gin.New()
	server.Use(PanicRecover())
	server.GET("/", handler)
	return server
}

func TestRecoveryHidesPanicDetails(t *testing.T) {
	server := newRecoveryTestServer(func(*gin.Context) { panic("secret-db-password") })
	w := httptest.NewRecorder()
	server.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
	require.Equal(t, http.StatusInternalServerError, w.Code)
	require.Contains(t, w.Body.String(), "new_api_panic")
	require.NotContains(t, w.Body.String(), "secret-db-password")
	require.NotContains(t, w.Body.String(), "github.com")
}

func TestRecoveryDoesNotAppendToStartedStream(t *testing.T) {
	server := newRecoveryTestServer(func(c *gin.Context) {
		c.Writer.Header().Set("Content-Type", "text/event-stream")
		_, _ = c.Writer.WriteString("data: partial\n\n")
		c.Writer.Flush()
		panic("mid-stream failure")
	})
	w := httptest.NewRecorder()
	server.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, "data: partial\n\n", w.Body.String())
	require.False(t, strings.Contains(w.Body.String(), "new_api_panic"))
}

// 日志轮转会关闭中间件启动时看到的文件；之后的 [GIN] 访问日志与 [Recovery] 堆栈
// 必须写进轮转后的新文件。
func TestAccessAndPanicLogsFollowLogRotation(t *testing.T) {
	previousMode, previousWriter, previousErrorWriter := gin.Mode(), gin.DefaultWriter, gin.DefaultErrorWriter
	previousLogDir := *common.LogDir
	gin.SetMode(gin.TestMode)
	*common.LogDir = t.TempDir()
	t.Cleanup(func() {
		common.LogWriterMu.Lock()
		gin.DefaultWriter, gin.DefaultErrorWriter = previousWriter, previousErrorWriter
		common.LogWriterMu.Unlock()
		gin.SetMode(previousMode)
		*common.LogDir = previousLogDir
	})

	logger.SetupLogger()
	firstPath := logger.GetCurrentLogPath()
	router := gin.New()
	router.Use(PanicRecover())
	SetUpLogger(router)
	router.GET("/ok/:step", func(c *gin.Context) { c.Status(http.StatusNoContent) })
	router.GET("/panic", func(c *gin.Context) { panic("rotation-panic-marker") })

	router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/ok/before-rotation", nil))
	content, err := os.ReadFile(firstPath)
	require.NoError(t, err)
	require.Contains(t, string(content), "/ok/before-rotation")

	// 新文件名按秒生成，同一秒内两次轮转可能复用旧名；无论哪种情况，旧描述符都已关闭，
	// 下面的断言只在写入走当前 writer 时成立。
	logger.SetupLogger()
	router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/ok/after-rotation?code=secret-code", nil))
	panicResponse := httptest.NewRecorder()
	router.ServeHTTP(panicResponse, httptest.NewRequest(http.MethodGet, "/panic", nil))
	require.Equal(t, http.StatusInternalServerError, panicResponse.Code)

	content, err = os.ReadFile(logger.GetCurrentLogPath())
	require.NoError(t, err)
	text := string(content)
	require.Contains(t, text, "/ok/after-rotation?code=***")
	require.NotContains(t, text, "secret-code")
	require.Contains(t, text, "[Recovery]")
	require.Contains(t, text, "rotation-panic-marker\n")
	require.Contains(t, text, "middleware/recover_test.go")
}
