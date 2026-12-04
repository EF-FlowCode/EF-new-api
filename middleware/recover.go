package middleware

import (
	"fmt"
	"net/http"

	"eflow.local/new-api/common"
	"github.com/gin-gonic/gin"
)

// PanicRecover 是全局 panic 恢复。gin 的 [Recovery] 堆栈经 common.ErrorLogWriter
// 写出，日志轮转后仍落到当前日志文件。
func PanicRecover() gin.HandlerFunc {
	return gin.CustomRecoveryWithWriter(common.ErrorLogWriter, recoverFromPanic)
}

// recoverFromPanic answers a recovered panic without echoing its details to the
// client. Once a response has started (for example an SSE stream) nothing can be
// appended safely, so the request is only logged and aborted.
func recoverFromPanic(c *gin.Context, err any) {
	common.SysLog(fmt.Sprintf("panic detected: %v", err))
	if c.Writer.Written() {
		c.Abort()
		return
	}
	c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
		"error": gin.H{
			"message": "Internal server error",
			"type":    "new_api_panic",
		},
	})
}
