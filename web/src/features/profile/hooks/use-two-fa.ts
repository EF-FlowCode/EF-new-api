import { useState, useEffect, useCallback } from 'react'
import { CALLER_HANDLED_REQUEST_CONFIG, get2FAStatus } from '@/lib/api'
import type { TwoFAStatus } from '../types'

// ============================================================================
// Two-FA Hook
// ============================================================================

/** eflow: 读取失败时 status 为 null，不能当成「未启用」。 */
export function useTwoFA() {
  const [loading, setLoading] = useState(true)
  const [status, setStatus] = useState<TwoFAStatus | null>(null)

  const fetchStatus = useCallback(async () => {
    try {
      setLoading(true)
      const response = await get2FAStatus(CALLER_HANDLED_REQUEST_CONFIG)
      setStatus(response.success && response.data ? response.data : null)
    } catch (error) {
      // eslint-disable-next-line no-console
      console.error('Failed to fetch 2FA status:', error)
      setStatus(null)
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    fetchStatus()
  }, [fetchStatus])

  return {
    status,
    loading,
    refetch: fetchStatus,
  }
}
