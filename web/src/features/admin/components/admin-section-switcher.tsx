import { useNavigate, useSearch } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'
import { cn } from '@/lib/utils'
import type { AdminSectionRef } from '../registry'

/**
 * eflow: 一个配置标签含多个旧分区时，标签内用这排二级切换选分区（?section=）。
 * 一个分区时不显示。返回当前分区 id。
 */
export function useAdminSection(sections: AdminSectionRef[]): string {
  const search = useSearch({ strict: false }) as { section?: string }
  const ids = sections.map((s) => s.id)
  return search.section && ids.includes(search.section) ? search.section : ids[0]
}

export function AdminSectionSwitcher({
  sections,
  active,
}: {
  sections: AdminSectionRef[]
  active: string
}) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  if (sections.length <= 1) return null
  return (
    <div
      role='tablist'
      className='bg-muted/40 mb-4 inline-flex max-w-full flex-wrap gap-1 rounded-lg p-1'
    >
      {sections.map((s) => (
        <button
          key={s.id}
          type='button'
          role='tab'
          aria-selected={s.id === active}
          onClick={() =>
            void navigate({
              to: '.',
              search: (prev: Record<string, unknown>) => ({ ...prev, section: s.id }),
            })
          }
          className={cn(
            'text-muted-foreground hover:text-foreground rounded-md px-3 py-1.5 text-sm transition-colors',
            s.id === active && 'bg-background text-foreground font-semibold shadow-xs'
          )}
        >
          {t(s.titleKey)}
        </button>
      ))}
    </div>
  )
}
