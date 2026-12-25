import { Suspense, useState, type ReactNode } from 'react'
import { Link, useNavigate } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'
import { cn } from '@/lib/utils'
import { Skeleton } from '@/components/ui/skeleton'
import { AppHeader } from '@/components/layout/components/app-header'
import { Main } from '@/components/layout/components/main'
import { PageFooterProvider } from '@/components/layout/components/page-footer'
import { FormNavigationGuard } from '@/features/system-settings/components/form-navigation-guard'
import { RiskyChangeConfirm } from '@/features/system-settings/components/risky-change-confirm'
import { useHasUnsavedChanges } from '@/features/system-settings/hooks/use-unsaved-changes'
import { AdminPageEmbedProvider } from '@/components/layout'
import { adminTabPath, type AdminObjectDef, type AdminTabDef } from '../registry'
import {
  AdminActionsProvider,
  AdminActionsSlot,
  useAdminActionsTarget,
} from './admin-actions'

type AdminPageProps = {
  object: AdminObjectDef
  tabs: AdminTabDef[]
  activeTab: AdminTabDef
  children: ReactNode
}

/**
 * eflow: 管理端唯一的页面骨架。
 * 标题行（对象名 + 摘要 + 主按钮插槽）→ 标签行 → 内容；页脚留给分页。
 * 标签组件用 <AdminPageActions> 把主按钮 / 「⋯」菜单放进标题行，用
 * <AdminPageSummary> 放一句动态摘要。
 */
export function AdminPage({ object, tabs, activeTab, children }: AdminPageProps) {
  const { t } = useTranslation()
  const hasUnsaved = useHasUnsavedChanges()
  const [footer, setFooter] = useState<HTMLDivElement | null>(null)
  const target = useAdminActionsTarget()

  return (
    <AdminActionsProvider value={target}>
      <PageFooterProvider container={footer}>
        <AppHeader />
        <FormNavigationGuard when={hasUnsaved} />
        <RiskyChangeConfirm />
        <Main>
          <div className='shrink-0 border-b px-3 pt-3 sm:px-5 sm:pt-4'>
            <div className='mx-auto w-full max-w-[1600px]'>
              <div className='flex flex-wrap items-center gap-x-3 gap-y-2'>
                <h1 className='text-lg font-bold tracking-tight'>
                  {t(object.titleKey)}
                </h1>
                <AdminActionsSlot name='summary' className='text-muted-foreground min-w-0 truncate text-sm' />
                <AdminActionsSlot
                  name='actions'
                  className='ms-auto flex max-w-full shrink-0 flex-wrap items-center gap-2'
                />
              </div>
              <AdminTabs object={object} tabs={tabs} activeTab={activeTab} />
            </div>
          </div>
          <div className='min-h-0 flex-1 overflow-auto px-3 py-3 sm:px-5 sm:py-4'>
            <div className='mx-auto w-full max-w-[1600px]'>
              <AdminPageEmbedProvider>
                <Suspense fallback={<TabSkeleton />}>{children}</Suspense>
              </AdminPageEmbedProvider>
            </div>
          </div>
          <div
            ref={setFooter}
            className='bg-background/95 shrink-0 border-t px-3 py-2.5 backdrop-blur empty:hidden sm:px-5'
          />
        </Main>
      </PageFooterProvider>
    </AdminActionsProvider>
  )
}

function AdminTabs({ object, tabs, activeTab }: Omit<AdminPageProps, 'children'>) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  if (tabs.length <= 1) return <div className='h-3' />
  return (
    <nav
      aria-label={t(object.titleKey)}
      className='-mb-px mt-2 flex gap-1 overflow-x-auto'
      role='tablist'
    >
      {tabs.map((tab) => {
        const active = tab.id === activeTab.id
        return (
          <Link
            key={tab.id}
            to={adminTabPath(object.id, tab.id)}
            role='tab'
            aria-selected={active}
            onClick={(e) => {
              // 保持点击区域为链接（可中键新开），常规点击走路由
              if (e.metaKey || e.ctrlKey) return
              e.preventDefault()
              void navigate({ to: adminTabPath(object.id, tab.id) })
            }}
            className={cn(
              'text-muted-foreground hover:text-foreground flex shrink-0 items-center gap-1 border-b-2 border-transparent px-3 py-2 text-sm transition-colors',
              active && 'border-primary text-primary font-semibold'
            )}
          >
            {t(tab.titleKey)}
            {tab.kind === 'config' && (
              <span className='text-muted-foreground/70 text-[10px] font-normal'>
                {t('Config')}
              </span>
            )}
          </Link>
        )
      })}
    </nav>
  )
}

function TabSkeleton() {
  return (
    <div className='space-y-3'>
      <Skeleton className='h-9 w-full max-w-md' />
      <Skeleton className='h-64 w-full' />
    </div>
  )
}
