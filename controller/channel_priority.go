package controller

import (
	"errors"
	"net/http"

	"eflow.local/new-api/common"
	"eflow.local/new-api/model"
	"github.com/gin-gonic/gin"
)

// GetChannelPriorityOrder 返回全部渠道的 (id, priority) 快照与修订号，
// 拖拽排序以它判断客户端是否基于最新数据（移植上游 5e9595190）。
func GetChannelPriorityOrder(c *gin.Context) {
	order, err := model.GetChannelPriorityOrder()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, order)
}

// ReorderChannelPriority 按拖拽落点重算优先级；preview=true 只计算不落库。
// 落库后同步 abilities.priority 并刷新渠道路由缓存。
func ReorderChannelPriority(c *gin.Context) {
	var move model.ChannelPriorityMove
	if err := common.DecodeJson(c.Request.Body, &move); err != nil {
		common.ApiErrorMsg(c, model.ErrChannelPriorityInvalid.Error())
		return
	}
	order, err := model.ReorderChannelPriority(move)
	if err != nil {
		if errors.Is(err, model.ErrChannelPriorityConflict) || errors.Is(err, model.ErrChannelPriorityInvalid) || errors.Is(err, model.ErrChannelPriorityRange) {
			common.ApiErrorMsg(c, err.Error())
		} else {
			common.SysError("failed to reorder channel priority: " + err.Error())
			c.JSON(http.StatusOK, gin.H{"success": false, "message": "调整渠道优先级失败，请稍后重试"})
		}
		return
	}
	if !move.Preview && len(order.Changes) > 0 {
		refreshChannelRuntimeCache()
	}
	common.ApiSuccess(c, order)
}
