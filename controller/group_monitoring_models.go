package controller

import (
	"net/http"

	perfmetrics "eflow.local/new-api/pkg/perf_metrics"
	"eflow.local/new-api/service"
	"eflow.local/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
)

// Both routes expose only the configured monitoring groups, never channel or
// request/token counts. Model performance failure does not hide group status.
func GetMonitoringModels(c *gin.Context) {
	setting := operation_setting.GetGroupMonitoringSetting()
	result, err := perfmetrics.QueryMonitoringModels(c.Request.Context(), service.MonitoredGroups(setting))
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"success": false, "message": "Failed to load model monitoring data"})
		return
	}
	// eflow: 按模型缓存命中率来自 Redis；读不到时保持 -1，不影响其它指标。
	service.FillModelCacheHitRates(c.Request.Context(), &result)
	c.JSON(http.StatusOK, gin.H{"success": true, "data": result})
}
