import type { ReactNode } from 'react'
import { SettingsLoadFallback } from '@/features/system-settings/components/settings-load-fallback'
import {
  getOptionValue,
  useSystemOptions,
} from '@/features/system-settings/hooks/use-system-options'

/**
 * eflow: 配置标签的数据加载：读系统选项，按 defaults 解析类型，加载中 / 失败显示统一占位。
 * render 拿到解析好的 settings。
 */
export function WithSystemOptions<T extends Record<string, unknown>>({
  defaults,
  transform,
  children,
}: {
  defaults: T
  /** 读到原始选项后的额外处理（如旧 key 迁移） */
  transform?: (settings: T, raw: Array<{ key: string; value: string }>) => T
  children: (settings: T) => ReactNode
}) {
  const { data, isError, refetch } = useSystemOptions()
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
  ) as unknown as T
  return <>{children(transform ? transform(parsed, data.data) : parsed)}</>
}
