import { useCallback, useRef, useState } from 'react'
import type { UseFormReturn } from 'react-hook-form'
import type { ChannelFormValues } from '../lib/channel-form'
import {
  EMPTY_MODEL_MAPPING_SYNC_BASELINE,
  getModelMappingSyncBaseline,
  syncModelsWithMapping,
  type ModelMappingSyncBaseline,
} from '../lib/model-mapping-sync'
import {
  formatModelsArray,
  parseModelsString,
} from '../lib/model-mapping-validation'

/**
 * eflow: model-list sync for redirects edited in the redirect panel or the
 * batch dialog (upstream's in-drawer syncModelsWithMapping / applyMappingPairs /
 * resetModelMappingSync, 0cde9d94f + be5e3153d).
 *
 * The switch is OFF by default (site owner decision 2026-12-06): mapping edits
 * leave the model list alone and the save-time missing-models dialog stays the
 * safety net. The drawer feeds the baseline from hydrateChannelMutation every
 * time a channel (or a new one) is loaded, so a sync never reverts changes made
 * for the previously edited channel.
 */
export function useModelMappingSync(form: UseFormReturn<ChannelFormValues>) {
  const [syncEnabled, setSyncEnabled] = useState(false)
  const baselineRef = useRef<ModelMappingSyncBaseline>(
    EMPTY_MODEL_MAPPING_SYNC_BASELINE
  )

  /** Starts over from a hydration baseline (channel loaded or switched). */
  const resetTo = useCallback((baseline: ModelMappingSyncBaseline) => {
    baselineRef.current = {
      aliases: [...baseline.aliases],
      targets: [...baseline.targets],
    }
  }, [])

  /** Treats `mapping` as already reflected in `models`. */
  const rebase = useCallback((mapping: string, models: string) => {
    baselineRef.current = getModelMappingSyncBaseline(mapping, models)
  }, [])

  /** Publishes request names and hides raw upstream names for `mapping`. */
  const syncModels = useCallback(
    (mapping: string) => {
      const current = form.getValues('models') || ''
      const result = syncModelsWithMapping(
        parseModelsString(current),
        mapping,
        baselineRef.current
      )
      if (!result) return
      baselineRef.current = result.baseline
      const next = formatModelsArray(result.models)
      if (next !== current) {
        form.setValue('models', next, { shouldDirty: true })
      }
    },
    [form]
  )

  /**
   * Syncs a change made in one step (a batch of pairs): edits made elsewhere
   * without syncing are taken as they are, so only this step is applied.
   */
  const syncChange = useCallback(
    (previousMapping: string, nextMapping: string) => {
      rebase(previousMapping, form.getValues('models') || '')
      syncModels(nextMapping)
    },
    [form, rebase, syncModels]
  )

  return {
    syncEnabled,
    setSyncEnabled,
    resetTo,
    rebase,
    syncModels,
    syncChange,
  }
}

export type ModelMappingSync = ReturnType<typeof useModelMappingSync>
