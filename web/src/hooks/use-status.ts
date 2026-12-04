import { useQuery } from '@tanstack/react-query'
import { statusQueryOptions } from '@/lib/status-query'
import type { SystemStatus } from '@/features/auth/types'

// Get initial cache from localStorage
function getInitialStatus(): SystemStatus | undefined {
  try {
    if (typeof window !== 'undefined') {
      const saved = window.localStorage.getItem('status')
      return saved ? (JSON.parse(saved) as SystemStatus) : undefined
    }
  } catch {
    /* empty */
  }
  return undefined
}

export function useStatus() {
  const { data, isLoading, error } = useQuery({
    ...statusQueryOptions,
    // Use localStorage data as initial data
    placeholderData: getInitialStatus(),
  })

  return {
    status: data ?? null,
    loading: isLoading,
    error,
  }
}
