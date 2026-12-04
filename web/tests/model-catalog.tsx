// Isolated browser fixture: production components, deterministic API responses.
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import i18n from 'i18next'
import { initReactI18next } from 'react-i18next'
import { ModelCatalogManager } from '../src/features/models/components/model-catalog-manager'
import { ModelCatalogPreview } from '../src/features/models/components/model-catalog-preview'
import { api } from '../src/lib/api'
import type { CatalogDocument, CatalogModel } from '../src/lib/model-catalog'
import { ModelIcon } from '../src/lib/model-icon'

await i18n.use(initReactI18next).init({
  lng: 'en',
  fallbackLng: 'en',
  resources: {},
  interpolation: { escapeValue: false },
})
const png =
  'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVQIHWP4z8DwHwAFgAI/ScLttAAAAABJRU5ErkJggg=='
const original: CatalogDocument = {
  version: 1,
  profiles: {},
  providers: [],
  assets: {},
  sources: {},
}
const before: CatalogModel = {
  model_name: 'hy4flash',
  brand: 'Hunyuan',
  vendor_name: '腾讯',
  description: 'Existing manual description',
  icon: png,
  icon_candidates: [png],
  issues: ['Specifications need review'],
  sources: { description: 'existing' },
}
const after: CatalogModel = {
  ...before,
  description: 'Reviewed description',
  issues: [],
}
const providers = [
  {
    id: 'builtin-hunyuan',
    name: 'Tencent',
    label: 'Hunyuan',
    vendor_name: '腾讯',
    icon: 'Hunyuan.Color',
    priority: 978,
  },
]
api.defaults.adapter = async (config) => {
  let data: unknown
  if (config.url?.endsWith('/audit')) data = { models: [before] }
  else if (config.url?.endsWith('/source-preview'))
    data = {
      document: {
        ...original,
        sources: {
          hy4flash: {
            description: 'New source candidate',
            url: 'https://example.com/source',
            checked_at: '2026-01-01',
          },
        },
      },
    }
  else if (config.url?.endsWith('/preview')) {
    document.documentElement.dataset.previewRequest = String(config.data)
    await new Promise((resolve) => setTimeout(resolve, 250))
    data = { hy4flash: { before, after } }
  } else if (config.url?.endsWith('/resolve')) data = { hy4flash: before }
  else if (config.method === 'put') {
    document.documentElement.dataset.saved = String(config.data)
    data = { revision: 'next' }
  } else data = { document: original, revision: 'initial', providers }
  return {
    status: 200,
    statusText: 'OK',
    config,
    headers: {},
    data: { success: true, data },
  }
}
const client = new QueryClient({
  defaultOptions: { queries: { retry: false } },
})
createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <QueryClientProvider client={client}>
      <div data-testid='fallback'>
        <ModelIcon
          candidates={[
            'NoSuchBrand.Color',
            `/api/model-catalog/assets/${'0'.repeat(64)}`,
            `/api/model-catalog/assets/${'0'.repeat(64)}`,
            png,
          ]}
        />
      </div>
      <div data-testid='hidden'>
        <ModelIcon candidates={[]} />
      </div>
      <ModelCatalogPreview name='hy4flash' />
      <ModelCatalogManager />
    </QueryClientProvider>
  </StrictMode>
)
