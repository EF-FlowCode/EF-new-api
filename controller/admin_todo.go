package controller

import (
	"eflow.local/new-api/common"
	"eflow.local/new-api/model"
	"eflow.local/new-api/setting"
	"github.com/gin-gonic/gin"
)

// GetAdminTodo 管理后台侧栏的待办数（eflow）。
//   - tickets：待处理（status=1）且当前账号可见的工单数。管理员算全部；客服算
//     分配给自己的 + 自己负责类型里的待认领工单，与 GetAllTickets 的可见范围一致。
//   - logs：需要 Root 复核的插件任务数（仅超级管理员）。
//
// 只读计数，失败的项返回 0，不影响页面。
func GetAdminTodo(c *gin.Context) {
	role := c.GetInt("role")
	userId := c.GetInt("id")
	out := gin.H{}

	open := model.TicketStatusOpen
	var tickets int64
	if role >= common.RoleAdminUser {
		tickets, _ = model.CountTickets(model.TicketQueryOptions{Status: open})
	} else {
		mine, _ := model.CountTickets(model.TicketQueryOptions{Status: open, AssigneeId: userId})
		tickets = mine
		if myTypes := setting.TicketTypesForUser(userId); len(myTypes) > 0 {
			pool, _ := model.CountTickets(model.TicketQueryOptions{Status: open, AssigneeId: -1, TypeIn: myTypes})
			tickets += pool
		}
	}
	out["tickets"] = tickets

	if role >= common.RoleRootUser {
		reviews, _ := model.CountReviewablePluginTasks()
		out["logs"] = reviews
	}
	common.ApiSuccess(c, out)
}
