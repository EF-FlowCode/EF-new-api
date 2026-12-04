package middleware

// eflow: 全站同时 in-flight 的请求数上限，给单次很重的路径（如使用日志同步导出）兜底。
// UserConcurrencyLimit 只管"每个用户最多 K 个"，挡不住很多用户同时各开一个；
// 这里不分用户，限制的是全站同一时刻的总数。

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// GlobalConcurrencyLimit 返回一个 gin 中间件，限制经过它的请求全站同时 in-flight 的数量。
// 占不到名额直接 429，响应风格与 UserConcurrencyLimit 一致（X-Eflow-Concurrency-Limit 头带 mark）。
// 同一个返回值挂到多条路由上时，这些路由共用一组名额。
// 建议挂在 UserConcurrencyLimit 之后：被每用户上限挡下的请求不占全站名额。
func GlobalConcurrencyLimit(mark string, maxInFlight int) func(c *gin.Context) {
	if maxInFlight <= 0 {
		// 0 视为禁用，跟其它限流中间件一致
		return defNext
	}
	slots := make(chan struct{}, maxInFlight)
	return func(c *gin.Context) {
		select {
		case slots <- struct{}{}:
		default:
			c.Header("X-Eflow-Concurrency-Limit", mark)
			c.Status(http.StatusTooManyRequests)
			c.Abort()
			return
		}
		defer func() { <-slots }()
		c.Next()
	}
}
