import {
  getOptionValue,
  useSystemOptions,
} from '@/features/system-settings/hooks/use-system-options'

/**
 * eflow: 管理端配置标签用的系统选项读取：按 defaults 解析类型。
 * 与 WithSystemOptions 相同数据源，供需要在一个标签里组合多个设置区的组件使用。
 */
export function useAdminSettings<T extends Record<string, unknown>>(
  defaults: T
): { settings: T | null; retry: () => void; failed: boolean } {
  const { data, isError, refetch } = useSystemOptions()
  if (!data?.data) {
    return {
      settings: null,
      retry: () => void refetch(),
      failed: isError || Boolean(data),
    }
  }
  const parsed = getOptionValue(
    data.data,
    defaults as Record<string, string | number | boolean | unknown[]>
  ) as unknown as T
  return { settings: parsed, retry: () => void refetch(), failed: false }
}
