// eflow: 任务日志标签 — /admin/logs/tasks
// UsageLogs 通过 URL params.section 切换到 task 视图；
// 在 /admin/logs/tasks 下 params.section 由 URL 路径最后一段提供 → 'tasks'（不是 'task'）。
// 单独从 feature 里引入 task 专用组件，绕过 UsageLogs 的分区路由逻辑。
import { UsageLogsProvider } from '@/features/usage-logs/components/usage-logs-provider'
import { UsageLogsTable } from '@/features/usage-logs/components/usage-logs-table'

export default function TasksTab() {
  return (
    <UsageLogsProvider>
      <UsageLogsTable logCategory='task' />
    </UsageLogsProvider>
  )
}
