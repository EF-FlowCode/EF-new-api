import {
  DEFAULT_CURRENCY_CONFIG,
  useSystemConfigStore,
  type CurrencyConfig,
  type CurrencyDisplayType,
  type SystemConfig,
} from '@/stores/system-config-store'
import { getStatus } from '@/lib/api'
import { DEFAULT_LOGO, DEFAULT_SYSTEM_NAME } from '@/lib/constants'
import type { SystemStatus } from '@/features/auth/types'

// eflow: 按上游 c79b74b68，/api/status 只走这一个共享查询（useStatus、系统配置自动加载、
// 启动时的标题/图标刷新都读 ['status']），并发读取只发一次请求，缓存新鲜时不再请求。

export interface StatusApiResponse {
  success: boolean
  data: {
    system_name?: string
    logo?: string
    footer_html?: string
    demo_site_enabled?: boolean
    display_in_currency?: boolean
    quota_display_type?: CurrencyDisplayType
    quota_per_unit?: number
    usd_exchange_rate?: number
    custom_currency_symbol?: string
    custom_currency_exchange_rate?: number
  }
}

function toNumber(value: unknown, fallback: number): number {
  if (typeof value === 'number' && !Number.isNaN(value)) return value
  if (typeof value === 'string') {
    const parsed = Number(value)
    if (!Number.isNaN(parsed)) return parsed
  }
  return fallback
}

/**
 * Map `/api/status` response data to our persisted system config structure
 */
export function mapStatusDataToConfig(
  data: StatusApiResponse['data'] | undefined
): Partial<SystemConfig> {
  if (!data) return {}

  const quotaDisplayType =
    (data.quota_display_type as CurrencyDisplayType | undefined) ??
    DEFAULT_CURRENCY_CONFIG.quotaDisplayType

  const currency: CurrencyConfig = {
    displayInCurrency:
      data.display_in_currency ?? DEFAULT_CURRENCY_CONFIG.displayInCurrency,
    quotaDisplayType,
    quotaPerUnit: toNumber(
      data.quota_per_unit,
      DEFAULT_CURRENCY_CONFIG.quotaPerUnit
    ),
    usdExchangeRate: toNumber(
      data.usd_exchange_rate,
      DEFAULT_CURRENCY_CONFIG.usdExchangeRate
    ),
    customCurrencySymbol:
      data.custom_currency_symbol?.trim() ||
      DEFAULT_CURRENCY_CONFIG.customCurrencySymbol,
    customCurrencyExchangeRate: toNumber(
      data.custom_currency_exchange_rate,
      DEFAULT_CURRENCY_CONFIG.customCurrencyExchangeRate
    ),
  }

  return {
    systemName: data.system_name || DEFAULT_SYSTEM_NAME,
    logo: data.logo || DEFAULT_LOGO,
    footerHtml: data.footer_html,
    demoSiteEnabled: data.demo_site_enabled,
    currency,
  }
}

export const STATUS_QUERY_KEY = ['status'] as const

/** 拉取状态并同步到系统配置与 localStorage（首屏占位用）。 */
export function createStatusQueryFn(
  fetchStatus: () => Promise<Record<string, unknown> | undefined> = getStatus
) {
  return async (): Promise<SystemStatus | null> => {
    const status = await fetchStatus()
    try {
      if (status) {
        const { setConfig } = useSystemConfigStore.getState()
        setConfig(mapStatusDataToConfig(status as StatusApiResponse['data']))
      }
    } catch (err) {
      if (import.meta.env?.DEV) {
        // eslint-disable-next-line no-console
        console.warn('[status] Failed to sync status to system config', err)
      }
    }
    try {
      if (typeof window !== 'undefined' && status) {
        window.localStorage.setItem('status', JSON.stringify(status))
      }
    } catch {
      /* empty */
    }
    return (status ?? null) as SystemStatus | null
  }
}

export const statusQueryOptions = {
  queryKey: STATUS_QUERY_KEY,
  queryFn: createStatusQueryFn(),
  // Data becomes stale after 5 minutes
  staleTime: 5 * 60 * 1000,
  // Cache expires after 30 minutes
  gcTime: 30 * 60 * 1000,
}
