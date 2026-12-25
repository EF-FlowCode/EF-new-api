import { createRoot } from 'react-dom/client'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import {
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  Outlet,
  RouterProvider,
  useParams,
} from '@tanstack/react-router'
import i18n from 'i18next'
import { initReactI18next } from 'react-i18next'
import { AppSidebar } from '../src/components/layout/components/app-sidebar'
import { getDomainTabItems } from '../src/components/layout/config/admin-domains'
import {
  SidebarInset,
  SidebarProvider,
  SidebarTrigger,
} from '../src/components/ui/sidebar'
import { LayoutProvider } from '../src/context/layout-provider'
import { SearchProvider } from '../src/context/search-provider'
import { SettingsWorkbench } from '../src/features/system-settings/components/settings-workbench'
import zh from '../src/i18n/locales/zh.json'
import { api } from '../src/lib/api'
import { useAuthStore } from '../src/stores/auth-store'

// eflow: 侧栏「设置模式」隔离验收页：真实 AppSidebar + SettingsWorkbench，接口全部本地
// 模拟，不连后端。以超级管理员身份进入 /system-settings/... 与 /channels。
await i18n.use(initReactI18next).init({
  lng: 'zh',
  fallbackLng: 'en',
  resources: { zh: { translation: zh.translation ?? zh } },
  interpolation: { escapeValue: false },
})
useAuthStore.getState().auth.setUser({
  id: 1,
  username: 'root',
  display_name: 'root',
  role: 100,
  status: 1,
} as never)
api.defaults.adapter = async (config) => ({
  config,
  status: 200,
  statusText: 'OK',
  headers: {},
  data: {
    success: true,
    message: '',
    data: config.url?.includes('notice') ? '' : [],
  },
})

const queryClient = new QueryClient({
  defaultOptions: { queries: { retry: false } },
})

// 测试入口不参与热更新；组件只在本文件里用。
// eslint-disable-next-line react-refresh/only-export-components
function SectionPage() {
  const { area, section } = useParams({ strict: false }) as {
    area: string
    section: string
  }
  return (
    <SettingsWorkbench
      items={getDomainTabItems(i18n.t, area, section)}
      activeSection={`${area}/${section}`}
    >
      <div id='current' className='rounded-md border p-6'>
        {area}/{section}
      </div>
    </SettingsWorkbench>
  )
}

// eslint-disable-next-line react-refresh/only-export-components
function Shell() {
  return (
    <LayoutProvider>
      <SearchProvider>
        <SidebarProvider defaultOpen>
          <AppSidebar />
          <SidebarInset className='h-svh'>
            <div className='flex items-center border-b p-2'>
              <SidebarTrigger aria-label='open sidebar' />
            </div>
            <div className='min-h-0 flex-1 p-4'>
              <Outlet />
            </div>
          </SidebarInset>
        </SidebarProvider>
      </SearchProvider>
    </LayoutProvider>
  )
}

const rootRoute = createRootRoute({ component: Shell })
const sectionRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/system-settings/$area/$section',
  component: SectionPage,
})
const channelsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/channels',
  component: () => <div id='current'>channels</div>,
})
const start = new URLSearchParams(location.search).get('start')
const router = createRouter({
  routeTree: rootRoute.addChildren([sectionRoute, channelsRoute]),
  history: createMemoryHistory({
    initialEntries: [start ?? '/system-settings/content/announcements'],
  }),
})

createRoot(document.getElementById('root')!).render(
  <QueryClientProvider client={queryClient}>
    <RouterProvider router={router} />
  </QueryClientProvider>
)
