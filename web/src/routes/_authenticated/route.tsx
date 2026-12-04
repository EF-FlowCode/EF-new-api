import { createFileRoute, redirect } from '@tanstack/react-router'
import { useAuthStore } from '@/stores/auth-store'
import { getSelf } from '@/lib/api'
import { ROLE } from '@/lib/roles'
import { AuthenticatedLayout } from '@/components/layout'
import { isPublicPath } from '@/components/layout/lib/public-paths'
import { isAdminOnlyPath } from '@/components/layout/lib/workspace-resolution'
import { RiskWarningDialog } from '@/features/auth/components/risk-warning-dialog'
import { isSessionExpiredError } from '@/features/auth/lib/session-expiry'

// 内存中的验证标记，避免同一会话中重复验证
let sessionVerified = false

// eflow: 已登录壳之外常驻一个风险警告弹窗。它读的是下面 beforeLoad（以及登录流程）
// 写进 auth store 的 /api/user/self 结果，所以挂在这里、不另发请求。
function AuthenticatedRoute() {
  return (
    <>
      <AuthenticatedLayout />
      <RiskWarningDialog />
    </>
  )
}

// eflow: 统一壳改造——公开页（模型广场 / 分组监控）也在带侧栏的统一壳内
// 渲染，访客无需登录即可浏览。这些路径前缀（见 isPublicPath）放行守卫；其余路径仍强制登录。

export const Route = createFileRoute('/_authenticated')({
  beforeLoad: async ({ location }) => {
    const { auth } = useAuthStore.getState()
    const pub = isPublicPath(location.pathname)

    // 本地没有用户信息：访客在公开页放行，其余跳登录页
    if (!auth.user) {
      if (pub) return
      throw redirect({
        to: '/sign-in',
        search: { redirect: location.href },
      })
    }

    // 本地有用户信息，但需要验证 session 是否有效（每个会话只验证一次）
    if (!sessionVerified) {
      const res = await getSelf().catch((error: unknown) =>
        isSessionExpiredError(error) ? { success: false } : null
      )
      if (res?.success && res.data) {
        // 验证成功，更新用户信息（可能有变化）
        auth.setUser(res.data)
        sessionVerified = true
      } else if (res) {
        // 仅明确的 401 会话失效才清缓存；网络错误和 5xx 留待下次导航重试。
        auth.reset()
        if (pub) return
        throw redirect({
          to: '/sign-in',
          search: { redirect: location.href },
        })
      }
    }

    // eflow: admin 工作区（运营页 channels/users/... + system-settings/*）纵深守卫。
    // 后端 AdminAuth/RootAuth 才是真正边界；这里是前端纵深防御 + 干净的 403 体验：
    // 非 staff（role < SUPPORT）即便手敲 /channels、/users 等 admin URL，也一律踢到
    // /403，不再加载 admin 页面外壳。system-settings/* 另有更严的 SUPER_ADMIN 守卫。
    // 只拦管理端专属路径；使用日志、审计日志、充值订单等共用页面普通用户也要进（看自己的）。
    const role = useAuthStore.getState().auth.user?.role ?? 0
    if (isAdminOnlyPath(location.pathname) && role < ROLE.SUPPORT) {
      throw redirect({ to: '/403' })
    }
  },
  component: AuthenticatedRoute,
})
