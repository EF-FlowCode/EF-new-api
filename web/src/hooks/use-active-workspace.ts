import { useLocation } from '@tanstack/react-router'
import { useAuthStore } from '@/stores/auth-store'
import {
  resolveWorkspaceId,
  type WorkspaceId,
} from '@/components/layout/lib/workspace-resolution'

/**
 * eflow: 当前显示哪个工作区——侧栏、工作区切换器、Ctrl K、页头都从这里读。
 * 2026-12-19 起只看路径：/admin/* 是管理端，其余是用户端（规则见
 * components/layout/lib/workspace-resolution.ts）。
 */
export function useActiveWorkspaceId(): WorkspaceId {
  const pathname = useLocation({ select: (location) => location.pathname })
  const role = useAuthStore((state) => state.auth.user?.role ?? 0)
  return resolveWorkspaceId({ pathname, role })
}
