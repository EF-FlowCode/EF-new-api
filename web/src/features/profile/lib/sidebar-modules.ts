export type SidebarModulesConfig = Record<string, Record<string, boolean>>

/** 未设置过或内容损坏都等于「不隐藏任何项」，与 useSidebarConfig 的读法一致。 */
export function parseUserSidebarModules(value?: string): SidebarModulesConfig {
  if (!value?.trim()) return {}
  try {
    const parsed: unknown = JSON.parse(value)
    return parsed && typeof parsed === 'object' && !Array.isArray(parsed)
      ? (parsed as SidebarModulesConfig)
      : {}
  } catch {
    return {}
  }
}

/** 只有明确存成 false 才是关闭。module 传 'enabled' 表示整个区域。 */
export function isSidebarSwitchOn(
  config: SidebarModulesConfig,
  section: string,
  module: string
): boolean {
  return config[section]?.[module] !== false
}

export function applySidebarSwitch(
  config: SidebarModulesConfig,
  section: string,
  module: string,
  value: boolean
): SidebarModulesConfig {
  return {
    ...config,
    [section]: { enabled: true, ...config[section], [module]: value },
  }
}
