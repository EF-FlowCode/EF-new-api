// eflow: 使用日志导出的查询参数。筛选栏的模型/Token/类型照常带上，时间段与分组用导出
// 对话框里选的；用户 ID 与渠道只在超级管理员导出（/api/log/export）时带上——普通用户
// 的自助导出不传渠道，后端也不解析。
import type { ExportLogsSelection } from '../components/dialogs/export-logs-dialog'
import type { CommonLogFilters } from '../types'
import { buildSearchParams } from './filter'
import { buildApiParams } from './utils'

export function buildLogExportParams(
  filters: CommonLogFilters,
  logType: string,
  selection: ExportLogsSelection,
  isSuperAdmin: boolean
): Record<string, unknown> {
  const params = buildApiParams({
    page: 1,
    pageSize: 0,
    searchParams: {
      ...buildSearchParams(filters, 'common'),
      ...(logType ? { type: [logType] } : {}),
      startTime: selection.start.getTime(),
      endTime: selection.end.getTime(),
    },
    columnFilters: [],
    isAdmin: false,
  }) as Record<string, unknown>
  delete params.p
  delete params.page_size
  delete params.group
  if (selection.group) params.group = selection.group
  if (isSuperAdmin) {
    if (selection.userId) params.user_id = selection.userId
    if (selection.channel) params.channel = selection.channel
  }
  return params
}
