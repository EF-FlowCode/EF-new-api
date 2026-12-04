import { useEffect, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { useAuthStore } from '@/stores/auth-store'
import { api } from '@/lib/api'
import type { CatalogModel } from '@/lib/model-catalog'
import { ModelIcon } from '@/lib/model-icon'
import { Badge } from '@/components/ui/badge'

/** Preview saved catalog rules for a new name without creating metadata rows. */
export function ModelCatalogPreview({ name }: { name: string }) {
  const { t } = useTranslation()
  const userId = useAuthStore((state) => state.auth.user?.id)
  const [settled, setSettled] = useState('')
  useEffect(() => {
    const timer = setTimeout(() => setSettled(name.trim()), 300)
    return () => clearTimeout(timer)
  }, [name])
  const query = useQuery({
    queryKey: ['model-catalog', userId, 'admin-preview', settled],
    enabled: !!userId && !!settled && settled === name.trim(),
    queryFn: async () => {
      const response = await api.post('/api/models/catalog/resolve', {
        models: [settled],
      })
      if (!response.data.success) throw new Error(response.data.message)
      return response.data.data as Record<string, CatalogModel>
    },
    select: (data) => data[settled],
    staleTime: 60_000,
    retry: false,
  })
  if (!name.trim() || settled !== name.trim()) return null
  return (
    <div className='space-y-2 rounded-md border p-3 text-sm'>
      <p className='text-muted-foreground'>
        {t('Saved catalog rules preview')}
      </p>
      {query.isError ? (
        <p>{t('Check failed')}</p>
      ) : (
        query.data && (
          <>
            <div className='flex items-center gap-2'>
              <ModelIcon candidates={query.data.icon_candidates} />
              <span>
                {query.data.brand ||
                  query.data.vendor_name ||
                  t('Unknown brand')}
              </span>
            </div>
            <div className='flex flex-wrap gap-2'>
              {query.data.issues?.map((issue) => (
                <Badge variant='outline' key={issue}>
                  {t(issue)}
                </Badge>
              ))}
            </div>
          </>
        )
      )}
    </div>
  )
}
