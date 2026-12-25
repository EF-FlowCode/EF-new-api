import { API_KEY_STATUS } from '../constants'
import type { ApiKey } from '../types'

/**
 * eflow: 密钥的实际状态。过期和额度耗尽不一定会写回 status，存着「启用」的密钥
 * 还要看过期时间和额度。后端 model.TokenStatusFilter 按同一口径筛选，两处要一起改。
 */
export function getApiKeyStatus(
  apiKey: Pick<
    ApiKey,
    'status' | 'expired_time' | 'remain_quota' | 'unlimited_quota'
  >,
  nowSeconds: number = Math.floor(Date.now() / 1000)
): number {
  if (apiKey.status !== API_KEY_STATUS.ENABLED) return apiKey.status
  if (apiKey.expired_time !== -1 && apiKey.expired_time < nowSeconds) {
    return API_KEY_STATUS.EXPIRED
  }
  if (!apiKey.unlimited_quota && apiKey.remain_quota <= 0) {
    return API_KEY_STATUS.EXHAUSTED
  }
  return API_KEY_STATUS.ENABLED
}
