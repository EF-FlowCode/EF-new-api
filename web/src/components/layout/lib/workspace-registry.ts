import { type TFunction } from 'i18next'
import { getSystemSettingsNavGroups } from '../config/system-settings.config'
import type { NavGroup } from '../types'
import { WORKSPACE_IDS, type WorkspaceId } from './workspace-resolution'

// eflow: 工作区 → 侧栏菜单的登记处。当前显示哪个工作区不在这里判定：
// 规则在 workspace-resolution.ts（纯函数），读取入口是 hooks/use-active-workspace.ts。
// WORKSPACE_IDS.SYSTEM_SETTINGS 这个 id 沿用上游的名字，语义是“管理工作区”。
export { WORKSPACE_IDS, type WorkspaceId }

/**
 * 某个工作区自带的侧栏分组。默认工作区返回 undefined，由调用方用
 * useSidebarData 的分组（依赖 /api/status 等运行时数据）。
 */
export function getWorkspaceNavGroups(
  workspaceId: WorkspaceId,
  t: TFunction
): NavGroup[] | undefined {
  return workspaceId === WORKSPACE_IDS.SYSTEM_SETTINGS
    ? getSystemSettingsNavGroups(t)
    : undefined
}
