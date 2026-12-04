import { useQuery } from '@tanstack/react-query'
import { useAuthStore } from '@/stores/auth-store'
import { api } from '@/lib/api'

export type CatalogModel = {
  model_name: string
  canonical?: string
  brand?: string
  vendor_name?: string
  icon?: string
  icon_candidates: string[]
  description?: string
  tags?: string
  context_window?: number
  specs?: CatalogSpecs
  issues?: string[]
  sources?: Record<string, string>
}

export type CatalogSpecs = {
  context?: number
  input?: number
  output?: number
  basis: string
  source_url: string
  checked_at: string
}

export type CatalogMode = 'auto' | 'locked' | 'hidden'
export type CatalogProfile = {
  canonical?: string
  brand?: string
  description?: string
  tags?: string
  icon?: string
  specs?: CatalogSpecs
  modes?: Partial<
    Record<'brand' | 'description' | 'tags' | 'icon' | 'specs', CatalogMode>
  >
}
export type CatalogProvider = {
  id: string
  name: string
  label: string
  vendor_name?: string
  icon: string
  priority: number
  pattern?: string
}
export type CatalogDocument = {
  version: 1
  profiles: Record<string, CatalogProfile>
  providers: CatalogProvider[]
  assets: Record<string, string>
  sources: Record<
    string,
    {
      description?: string
      tags?: string
      icon?: string
      specs?: CatalogSpecs
      url: string
      checked_at: string
    }
  >
}

type Pending = {
  names: string[]
  userId: number
  resolve: (value: Record<string, CatalogModel>) => void
  reject: (error: unknown) => void
}
let pending: Pending[] = []
let timer: ReturnType<typeof setTimeout> | undefined

// Log cells share a request instead of making one HTTP call per row. The
// query cache is scoped to the signed-in user; no metadata rules live here.
function requestModels(
  names: string[],
  userId: number
): Promise<Record<string, CatalogModel>> {
  return new Promise((resolve, reject) => {
    pending.push({ names, userId, resolve, reject })
    timer ??= setTimeout(async () => {
      const batch = pending
      pending = []
      timer = undefined
      try {
        const activeId = useAuthStore.getState().auth.user?.id
        const active = batch.filter((item) => item.userId === activeId)
        for (const item of batch.filter((item) => item.userId !== activeId))
          item.reject(new Error('Session changed'))
        const all = [...new Set(active.flatMap((item) => item.names))]
        const result: Record<string, CatalogModel> = {}
        for (let start = 0; start < all.length; start += 500) {
          const response = await api.post('/api/model-catalog/resolve', {
            models: all.slice(start, start + 500),
          })
          if (!response.data.success) throw new Error(response.data.message)
          Object.assign(result, response.data.data)
        }
        for (const item of active) {
          if (useAuthStore.getState().auth.user?.id === activeId)
            item.resolve(result)
          else item.reject(new Error('Session changed'))
        }
      } catch (error) {
        for (const item of batch) item.reject(error)
      }
    }, 10)
  })
}

export function useModelCatalog(models: readonly string[], enabled = true) {
  const userId = useAuthStore((state) => state.auth.user?.id)
  const names = [...new Set(models.filter(Boolean))].sort()
  return useQuery({
    queryKey: ['model-catalog', userId, names],
    queryFn: () => requestModels(names, userId!),
    enabled: enabled && Boolean(userId) && names.length > 0,
    staleTime: 60_000,
    refetchInterval: 60_000,
    retry: false,
  })
}
