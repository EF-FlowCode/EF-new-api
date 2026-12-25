import { useCallback, useRef, useState } from 'react'
import i18next from 'i18next'
import { toast } from 'sonner'
import { useStatus } from '@/hooks/use-status'

/**
 * Hook for managing Turnstile verification
 */
export function useTurnstile() {
  const { status } = useStatus()
  const token = useRef('')
  const [challengeId, setChallengeId] = useState(0)
  const setTurnstileToken = useCallback((value: string) => {
    token.current = value
  }, [])
  const clearTurnstileToken = useCallback(() => {
    token.current = ''
  }, [])
  const isTurnstileEnabled = !!status?.turnstile_check
  const turnstileSiteKey = status?.turnstile_site_key || ''

  // Clear synchronously before sending. Another click in the same render
  // must not reuse this token, even if the request eventually fails.
  const consumeTurnstileToken = (): string | null => {
    if (!isTurnstileEnabled) return ''
    const value = token.current
    if (!value || !turnstileSiteKey) {
      toast.info(
        i18next.t('Please wait a moment, human check is initializing...')
      )
      return null
    }
    clearTurnstileToken()
    setChallengeId((id) => id + 1)
    return value
  }

  return {
    isTurnstileEnabled,
    turnstileSiteKey,
    challengeId,
    setTurnstileToken,
    clearTurnstileToken,
    consumeTurnstileToken,
  }
}
