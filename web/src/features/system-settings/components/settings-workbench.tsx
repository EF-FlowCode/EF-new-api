import { useMemo, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { findPageOf } from '@/components/layout/config/admin-domains'
import {
  SettingsSectionTabs,
  type SettingsSectionNavItem,
} from './settings-section-tabs'

type SettingsWorkbenchProps = {
  /** 当前分区所在页面的全部分区（页面顶部页签；只有一个分区时不显示） */
  items: SettingsSectionNavItem[]
  /** 当前分区，格式 `area/section` */
  activeSection: string
  children: ReactNode
}

/**
 * eflow: 设置中心的内容区。分类导航在侧栏（进入设置后侧栏整体切成设置分类），
 * 这里只放：所属领域 · 页面标题，页面有多个分区时下面是页签，然后是当前分区的表单。
 * 手机与电脑同一套布局，不再另放分类列或抽屉。
 */
export function SettingsWorkbench({
  items,
  activeSection,
  children,
}: SettingsWorkbenchProps) {
  const { t } = useTranslation()
  const heading = useMemo(() => {
    const [area, section] = activeSection.split('/')
    const found = findPageOf(area, section)
    return found
      ? { domain: t(found.domain.titleKey), page: t(found.page.titleKey) }
      : null
  }, [activeSection, t])

  return (
    <div className='h-full w-full overflow-y-auto scroll-smooth pb-12'>
      <div className='mx-auto w-full max-w-[1340px] min-w-0'>
        {heading && (
          <header className='mb-3'>
            <div className='text-muted-foreground text-[11px] font-semibold tracking-wide'>
              {heading.domain}
            </div>
            <h1 className='text-base font-bold tracking-tight sm:text-lg'>
              {heading.page}
            </h1>
          </header>
        )}
        <SettingsSectionTabs items={items} activeSection={activeSection} />
        <div className='min-w-0 space-y-4'>{children}</div>
      </div>
    </div>
  )
}
