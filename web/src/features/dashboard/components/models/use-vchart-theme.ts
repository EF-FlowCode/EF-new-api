import { useEffect, useState } from 'react'
import { useTheme } from '@/context/theme-provider'

/** 按需加载 VChart 并切到当前主题；ready 之前不要渲染图表 */
export function useVChartTheme(): { ready: boolean; theme: 'dark' | 'light' } {
  const { resolvedTheme } = useTheme()
  const theme = resolvedTheme === 'midnight' ? 'dark' : 'light'
  const [appliedTheme, setAppliedTheme] = useState<string | null>(null)

  useEffect(() => {
    let cancelled = false
    void import('@visactor/vchart').then(({ ThemeManager }) => {
      if (cancelled) return
      ThemeManager.setCurrentTheme(theme)
      setAppliedTheme(theme)
    })
    return () => {
      cancelled = true
    }
  }, [theme])

  return { ready: appliedTheme === theme, theme }
}
