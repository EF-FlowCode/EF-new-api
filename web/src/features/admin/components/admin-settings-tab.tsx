import { useSearch } from '@tanstack/react-router'
import type { ReactNode } from 'react'
import {
  getOptionValue,
  useSystemOptions,
} from '@/features/system-settings/hooks/use-system-options'
import { SettingsLoadFallback } from '@/features/system-settings/components/settings-load-fallback'
import { AdminSectionSwitcher, useAdminSection } from './admin-section-switcher'
import type { AdminSectionRef } from '../registry'

/**
 * eflow: 管理端配置标签的通用骨架。
 * 从 ?section= 读取当前分区（代替旧 SettingsPage 的 $section 路径参数），
 * 加载系统选项后交给 render 渲染具体内容。
 */
export function AdminSettingsTab<
  T extends Record<string, string | number | boolean | unknown[]>,
>({
  defaults,
  sections,
  children,
  transform,
}: {
  defaults: T
  sections?: AdminSectionRef[]
  transform?: (settings: T, raw: Array<{ key: string; value: string }>) => T
  children: (settings: T, sectionId: string) => ReactNode
}) {
  const { data, isError, refetch } = useSystemOptions()
  const search = useSearch({ strict: false }) as { section?: string }
  const activeSectionId = useAdminSection(sections ?? [])

  if (!data?.data) {
    return (
      <SettingsLoadFallback
        failed={isError || Boolean(data)}
        onRetry={() => void refetch()}
      />
    )
  }

  const parsed = getOptionValue(
    data.data,
    defaults as Record<string, string | number | boolean | unknown[]>
  ) as T
  const settings = transform ? transform(parsed, data.data) : parsed
  const sectionId =
    sections && sections.length > 0
      ? activeSectionId
      : (search.section ?? '')

  return (
    <div className='space-y-6'>
      {sections && sections.length > 1 && (
        <AdminSectionSwitcher sections={sections} active={activeSectionId} />
      )}
      {children(settings, sectionId)}
    </div>
  )
}
