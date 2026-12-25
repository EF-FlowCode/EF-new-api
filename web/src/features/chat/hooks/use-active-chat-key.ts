import { useQuery } from '@tanstack/react-query'
import i18next from 'i18next'
import { useAuthStore } from '@/stores/auth-store'
import { CALLER_HANDLED_REQUEST_CONFIG } from '@/lib/api'
import {
  getServerErrorStatus,
  requireServerSuccess,
} from '@/lib/server-error-message'
import { fetchTokenKey, getApiKeys } from '@/features/keys/api'
import { API_KEY_STATUS } from '@/features/keys/constants'

/** 账号下没有启用的密钥：要去创建或启用，重试没有用 */
export class NoActiveChatKeyError extends Error {
  constructor() {
    super(i18next.t('Create or enable an API key first.'))
    this.name = 'NoActiveChatKeyError'
  }
}

/**
 * Resolve the first enabled API key as a full `sk-` key for chat links.
 * The token list only returns masked keys, so the real key is fetched
 * separately — external clients cannot authenticate with a masked one.
 */
export async function fetchActiveChatKey(): Promise<string> {
  try {
    const result = await getApiKeys(
      { p: 1, size: 50 },
      CALLER_HANDLED_REQUEST_CONFIG
    )
    requireServerSuccess(result)
    const items = result.data?.items ?? []
    const active = items.find((item) => item.status === API_KEY_STATUS.ENABLED)
    if (!active) throw new NoActiveChatKeyError()
    const keyResult = await fetchTokenKey(active.id)
    requireServerSuccess(keyResult)
    if (!keyResult.data?.key) throw new Error('empty key')
    return `sk-${keyResult.data.key}`
  } catch (error) {
    // 401 原样抛出，由全局处理跳转登录
    if (
      error instanceof NoActiveChatKeyError ||
      getServerErrorStatus(error) === 401
    ) {
      throw error
    }
    throw new Error(i18next.t('Failed to load API keys'), { cause: error })
  }
}

/**
 * Get the currently active API key for chat links. The cache is scoped to the
 * signed-in user so switching accounts never reuses another account's key.
 */
export function useActiveChatKey(enabled: boolean) {
  const userId = useAuthStore((state) => state.auth.user?.id)
  return useQuery({
    queryKey: ['chat-active-key', userId],
    queryFn: fetchActiveChatKey,
    enabled: enabled && userId != null,
    staleTime: 5 * 60 * 1000,
    gcTime: 10 * 60 * 1000,
    // 侧栏每个页面都会用到，只补试一次；页面上有重试按钮
    retry: (failureCount, error) =>
      failureCount < 1 &&
      !(error instanceof NoActiveChatKeyError) &&
      ![401, 403, 429].includes(getServerErrorStatus(error) ?? 0),
    // 聊天页自己显示失败和重试；侧栏也用这个查询，不能因此把别的页面带到 /500
    meta: { handlesServerError: true },
  })
}
