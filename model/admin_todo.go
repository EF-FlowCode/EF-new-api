package model

// eflow: 管理后台侧栏待办数（GET /api/admin/todo）用的计数。

// CountTickets 按与列表相同的过滤条件计数，不取数据。
func CountTickets(options TicketQueryOptions) (int64, error) {
	var total int64
	err := applyTicketFilters(DB.Model(&Ticket{}), options).Count(&total).Error
	return total, err
}

// CountReviewablePluginTasks 需要 Root 复核的插件任务数（提交中 / 提交结果待核对 / 待结算）。
func CountReviewablePluginTasks() (int64, error) {
	var total int64
	err := DB.Model(&Task{}).
		Where("status IN ?", []TaskStatus{TaskStatusSubmitting, TaskStatusSubmitUnknown, TaskStatusBillingPending}).
		Where("JSON_TYPE(JSON_EXTRACT(private_data, '$.plugin')) = 'OBJECT'").
		Count(&total).Error
	return total, err
}
