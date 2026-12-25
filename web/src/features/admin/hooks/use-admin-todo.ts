import { useQuery } from '@tanstack/react-query'
import { api } from '@/lib/api'
import { useAuthStore } from '@/stores/auth-store'
import { ROLE } from '@/lib/roles'

/** eflow: 管理后台侧栏待办数（GET /api/admin/todo），key 为对象 id。每分钟刷新。 */
export function useAdminTodo(enabled: boolean): Record<string, number> {
  const role = useAuthStore((s) => s.auth.user?.role ?? 0)
  const { data } = useQuery({
    queryKey: ['admin-todo'],
    queryFn: async () => {
      const res = await api.get<{ success: boolean; data?: Record<string, number> }>(
        '/api/admin/todo',
        { skipErrorHandler: true, skipBusinessError: true }
      )
      return res.data?.data ?? {}
    },
    enabled: enabled && role >= ROLE.SUPPORT,
    refetchInterval: 60_000,
    staleTime: 30_000,
    retry: false,
  })
  return data ?? {}
}
