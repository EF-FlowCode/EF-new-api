import { useLocation } from '@tanstack/react-router'
import { useAuthStore } from '@/stores/auth-store'
import { getCookie } from '@/lib/cookies'
import { cn } from '@/lib/utils'
import { LayoutProvider } from '@/context/layout-provider'
import { SearchProvider } from '@/context/search-provider'
import { SidebarInset, SidebarProvider } from '@/components/ui/sidebar'
import { AnimatedOutlet } from '@/components/page-transition'
import { SkipToMain } from '@/components/skip-to-main'
import { shouldRenderAuthenticatedShell } from '../lib/public-paths'
import { AppSidebar } from './app-sidebar'
import { ProjectAttribution } from './footer'

type AuthenticatedLayoutProps = {
  children?: React.ReactNode
}

export function AuthenticatedLayout(props: AuthenticatedLayoutProps) {
  const defaultOpen = getCookie('sidebar_state') !== 'false'
  const signedIn = useAuthStore((s) => !!s.auth.user)
  const pathname = useLocation({ select: (location) => location.pathname })
  // 退出登录后卸载非公开页，避免其查询在跳转/刷新前用空凭据重新请求并弹出会话过期提示。
  if (!shouldRenderAuthenticatedShell(signedIn, pathname)) return null

  return (
    <LayoutProvider>
      <SearchProvider>
        <SidebarProvider defaultOpen={defaultOpen}>
          <SkipToMain />
          <AppSidebar />
          <SidebarInset
            className={cn(
              '@container/content',
              'h-svh',
              'peer-data-[variant=inset]:h-[calc(100svh-(var(--spacing)*4))]'
            )}
          >
            <div className='flex min-h-0 flex-1 flex-col'>
              {props.children ?? <AnimatedOutlet />}
            </div>
            {/* eflow: AGPLv3 §7/§13 常驻署名条——每页可见的 footer 归属位置。
                上游 Footer 组件在单壳重构后成了未挂载的死代码，这里重新挂上
                ProjectAttribution（QuantumNous 原项目链接 + 署名原文 + §13 修改版源码链接）。 */}
            <footer className='shrink-0 border-t px-4 py-1.5'>
              <ProjectAttribution currentYear={new Date().getFullYear()} />
            </footer>
          </SidebarInset>
        </SidebarProvider>
      </SearchProvider>
    </LayoutProvider>
  )
}
