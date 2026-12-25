package controller

import (
	"errors"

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
		common.ApiErrorT(c, model.ErrChannelPriorityInvalid.Error())
		return
	}
	order, err := model.ReorderChannelPriority(move)
	if err != nil {
		// 三个哨兵错误的英文原文就是控制台语言文件的 key（登记在 static-keys.ts）。
		if errors.Is(err, model.ErrChannelPriorityConflict) || errors.Is(err, model.ErrChannelPriorityInvalid) || errors.Is(err, model.ErrChannelPriorityRange) {
			common.ApiErrorT(c, err.Error())
		} else {
			common.SysError("failed to reorder channel priority: " + err.Error())
			common.ApiErrorT(c, "Failed to adjust channel priority. Please try again later")
		}
		return
	}
	if !move.Preview && len(order.Changes) > 0 {
		refreshChannelRuntimeCache()
	}
	common.ApiSuccess(c, order)
}
