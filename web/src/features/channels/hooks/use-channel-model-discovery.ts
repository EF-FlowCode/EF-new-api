/*
 * eflow: inline model discovery for the channel editor (adapted from upstream
 * hooks/use-channel-model-discovery.ts). Which request runs is decided by
 * planModelDiscovery; this hook only runs it and keeps the result.
 *
 * A result belongs to the plan it was fetched with. When the connection
 * settings change, the live plan differs and the result reads as `stale`
 * (its models are kept but should be fetched again). A blocked plan is shown
 * as `blocked` with its reason instead of a toast.
 */
import { useCallback, useRef, useState } from 'react'
import { CALLER_HANDLED_REQUEST_CONFIG } from '@/lib/api'
import { getServerErrorMessage } from '@/lib/server-error-message'
import { fetchModels, fetchUpstreamModels } from '../api'
import {
  executeModelDiscovery,
  type ModelDiscoveryBlockReason,
  type ModelDiscoveryPlan,
} from '../lib/channel-mutation-workflow'

export type ChannelModelDiscoveryStatus =
  | 'idle'
  | 'loading'
  | 'success'
  | 'error'
  | 'stale'
  | 'blocked'

type Snapshot = {
  status: 'loading' | 'success' | 'error' | 'blocked'
  planKey: string
  models: string[]
  error?: string
  reason?: ModelDiscoveryBlockReason
}

export type ChannelModelDiscovery = {
  status: ChannelModelDiscoveryStatus
  models: string[]
  error?: string
  reason?: ModelDiscoveryBlockReason
  fetch: (plan: ModelDiscoveryPlan) => Promise<void>
  reset: () => void
}

/** Identity of a plan: two plans with the same key send the same request. */
export function modelDiscoveryPlanKey(plan: ModelDiscoveryPlan): string {
  return JSON.stringify(plan)
}

const discoveryFetchers = {
  fetchSavedModels: (channelId: number) =>
    fetchUpstreamModels(channelId, CALLER_HANDLED_REQUEST_CONFIG),
  fetchPreviewModels: fetchModels,
}

export function useChannelModelDiscovery(
  livePlanKey: string
): ChannelModelDiscovery {
  const [snapshot, setSnapshot] = useState<Snapshot | null>(null)
  const sequence = useRef(0)

  const fetch = useCallback(async (plan: ModelDiscoveryPlan) => {
    const planKey = modelDiscoveryPlanKey(plan)
    const requestSequence = ++sequence.current
    if (plan.kind === 'blocked') {
      setSnapshot((previous) => ({
        status: 'blocked',
        planKey,
        models: previous?.models ?? [],
        reason: plan.reason,
      }))
      return
    }
    setSnapshot((previous) => ({
      status: 'loading',
      planKey,
      models: previous?.models ?? [],
    }))
    try {
      const result = await executeModelDiscovery(plan, discoveryFetchers)
      if (requestSequence !== sequence.current) return
      if (result.kind === 'fetched') {
        setSnapshot({ status: 'success', planKey, models: result.models })
      } else {
        setSnapshot((previous) => ({
          status: 'error',
          planKey,
          models: previous?.models ?? [],
          error: result.message,
        }))
      }
    } catch (error) {
      if (requestSequence !== sequence.current) return
      setSnapshot((previous) => ({
        status: 'error',
        planKey,
        models: previous?.models ?? [],
        error: getServerErrorMessage(error, '') || undefined,
      }))
    }
  }, [])

  const reset = useCallback(() => {
    sequence.current += 1
    setSnapshot(null)
  }, [])

  let status: ChannelModelDiscoveryStatus = 'idle'
  if (snapshot?.status === 'loading') {
    status = 'loading'
  } else if (snapshot && snapshot.planKey === livePlanKey) {
    status = snapshot.status
  } else if (snapshot && snapshot.models.length > 0) {
    status = 'stale'
  }

  return {
    status,
    models: snapshot?.models ?? [],
    error: status === 'error' ? snapshot?.error : undefined,
    reason: status === 'blocked' ? snapshot?.reason : undefined,
    fetch,
    reset,
  }
}
