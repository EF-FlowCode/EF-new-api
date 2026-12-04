import { useEffect, useSyncExternalStore } from 'react'
import { useLocation } from '@tanstack/react-router'
import { useAuthStore } from '@/stores/auth-store'
import { workspaceMemory } from '@/components/layout/lib/workspace-memory'
import {
  nextRememberedWorkspace,
  resolveWorkspaceId,
  type WorkspaceId,
} from '@/components/layout/lib/workspace-resolution'

/**
 * eflow: 当前显示哪个工作区——侧栏、工作区切换器、菜单搜索、页头样式都从这里读，
 * 不再各自按路径判断。规则见 components/layout/lib/workspace-resolution.ts。
 */
export function useActiveWorkspaceId(): WorkspaceId {
  const pathname = useLocation({ select: (location) => location.pathname })
  const role = useAuthStore((state) => state.auth.user?.role ?? 0)
  const remembered = useSyncExternalStore(
    workspaceMemory.subscribe,
    workspaceMemory.get,
    workspaceMemory.get
  )
  return resolveWorkspaceId({ pathname, role, remembered })
}

/**
 * 路径变化时更新“上一次所在的工作区”。只在路径或角色变化时写，不跟随记录本身变化：
 * 显式切换（switchWorkspace）先写记录再导航，导航完成前不能被当前路径改回去。
 * 整个应用只需要挂一处（侧栏）。
 */
export function useRememberWorkspaceOnNavigation(): void {
  const pathname = useLocation({ select: (location) => location.pathname })
  const role = useAuthStore((state) => state.auth.user?.role ?? 0)

  useEffect(() => {
    const next = nextRememberedWorkspace({
      pathname,
      role,
      remembered: workspaceMemory.get(),
    })
    if (next) workspaceMemory.set(next)
  }, [pathname, role])
}

/** 显式切换工作区并记住：工作区切换器、“管理员”按钮、菜单搜索选中条目时调用。 */
export function switchWorkspace(workspaceId: WorkspaceId): void {
  workspaceMemory.set(workspaceId)
}
