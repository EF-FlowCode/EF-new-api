// Browser fixture: the production table, query lifecycle and delete dialog.
/* eslint-disable react-refresh/only-export-components -- Standalone test entry point. */
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import {
  createRootRoute,
  createRoute,
  createRouter,
  Outlet,
  RouterProvider,
} from '@tanstack/react-router'
import i18n from 'i18next'
import { initReactI18next } from 'react-i18next'
import { PageFooterProvider } from '../src/components/layout/components/page-footer'
import { ApiKeysProvider } from '../src/features/keys/components/api-keys-provider'
import { ApiKeysTable } from '../src/features/keys/components/api-keys-table'
import { apiKeySchema } from '../src/features/keys/types'
import { api } from '../src/lib/api'

await i18n.use(initReactI18next).init({
  lng: 'en',
  fallbackLng: 'en',
  resources: {},
  interpolation: { escapeValue: false },
})

const queryClient = new QueryClient({
  defaultOptions: { queries: { retry: false, refetchOnWindowFocus: false } },
})
let holdRequests = false
let pending: (() => void)[] = []
let keys = [1, 2, 3, 4].map((id) =>
  apiKeySchema.parse({
    id,
    name: `key-${id}`,
    key: 'masked',
    status: id % 2 === 1 ? 1 : 2,
    remain_quota: 10000,
    used_quota: 0,
    unlimited_quota: false,
    expired_time: -1,
    created_time: 1,
    accessed_time: 1,
    model_limits_enabled: false,
  })
)
const deleted: number[][] = []

api.defaults.adapter = async (config) => {
  const url = new URL(config.url ?? '/', location.origin)
  let data: unknown = {}
  if (url.pathname === '/api/token/batch') {
    const body = JSON.parse(config.data) as { ids: number[] }
    deleted.push(body.ids)
    document.getElementById('deleted')!.textContent = JSON.stringify(deleted)
    keys = keys.filter((key) => !body.ids.includes(key.id))
    data = body.ids.length
  } else if (
    url.pathname === '/api/token/' ||
    url.pathname === '/api/token/search'
  ) {
    document.documentElement.dataset.request = url.search
    if (holdRequests) {
      await new Promise<void>((resolve) => pending.push(resolve))
    }
    const page = Number(url.searchParams.get('p') ?? 1)
    const size = Number(url.searchParams.get('size') ?? 2)
    let rows = [...keys]
    if (url.searchParams.get('sort_by')) rows.reverse()
    const keyword = url.searchParams.get('keyword')?.replaceAll('%', '')
    if (keyword) rows = rows.filter((key) => key.name.includes(keyword))
    const status = url.searchParams.get('status')
    if (status) rows = rows.filter((key) => String(key.status) === status)
    data = {
      items: rows.slice((page - 1) * size, page * size),
      total: rows.length,
      page,
      page_size: size,
    }
  }
  return {
    config,
    status: 200,
    statusText: 'OK',
    headers: {},
    data: { success: true, data },
  }
}

function Fixture() {
  return (
    <PageFooterProvider container={document.getElementById('footer')}>
      <ApiKeysProvider>
        <ApiKeysTable />
      </ApiKeysProvider>
    </PageFooterProvider>
  )
}

const rootRoute = createRootRoute({ component: Outlet })
const authRoute = createRoute({
  getParentRoute: () => rootRoute,
  id: '_authenticated',
})
const keysRoute = createRoute({
  getParentRoute: () => authRoute,
  path: 'keys/',
  component: Fixture,
  validateSearch: (search) => ({
    page: Number(search.page ?? 1),
    pageSize: Number(search.pageSize ?? 2),
    filter: typeof search.filter === 'string' ? search.filter : '',
    status: Array.isArray(search.status) ? search.status : [],
  }),
})
const router = createRouter({
  routeTree: rootRoute.addChildren([authRoute.addChildren([keysRoute])]),
})

Object.assign(window, {
  selectionFixture: {
    hold: () => {
      holdRequests = true
    },
    release: () => {
      holdRequests = false
      const requests = pending
      pending = []
      requests.forEach((resolve) => resolve())
    },
    refresh: () => queryClient.invalidateQueries({ queryKey: ['keys'] }),
    replaceRows: () => {
      keys = keys.map((key) => ({
        ...key,
        id: key.id + 10,
        name: `replacement-${key.id}`,
      }))
      return queryClient.invalidateQueries({ queryKey: ['keys'] })
    },
    setStatus: () =>
      router.navigate({
        to: '/keys',
        search: { page: 1, pageSize: 2, filter: '', status: ['2'] },
      }),
  },
})

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  </StrictMode>
)
