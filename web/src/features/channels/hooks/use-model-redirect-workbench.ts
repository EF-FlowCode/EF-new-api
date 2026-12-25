import { type RefObject, useCallback, useEffect, useRef, useState } from 'react'
import type { UseFormReturn } from 'react-hook-form'
import type {
  ModelMappingBatchResult,
  ModelMappingBatchSource,
} from '../components/model-mapping-batch-dialog'
import type { ModelMappingDraftRequest } from '../components/model-mapping-editor'
import type { ChannelFormValues } from '../lib/channel-form'
import {
  mergeModelMappingPairs,
  type ModelMappingPair,
} from '../lib/model-mapping-rules'
import type { ModelMappingSync } from './use-model-mapping-sync'
import {
  REDIRECT_PANEL_MIN_VIEWPORT,
  useRedirectPanelPlacement,
} from './use-redirect-panel-placement'

const isWideViewport = () => window.innerWidth >= REDIRECT_PANEL_MIN_VIEWPORT

/**
 * eflow: state of the model redirect workbench in the channel drawer (upstream
 * keeps it inside its drawer, 0cde9d94f / db536ec8b / be5e3153d):
 *
 * - the batch mapping dialog and merging its pairs into `model_mapping`
 *   (applyMappingPairs, rebasing before a synced batch);
 * - the floating redirect panel, offered only on viewports at least 1280px
 *   wide; narrower screens edit mappings on the routing tab;
 * - draft requests that open a mapping row for a model picked elsewhere
 *   (requestMappingDraft / redirectFetchedModel are what the upstream model
 *   selection and the model configuration dialog call).
 */
export function useModelRedirectWorkbench(options: {
  form: UseFormReturn<ChannelFormValues>
  mappingSync: ModelMappingSync
  /** Element inside the sheet; the panel starts beside the sheet. */
  anchorRef: RefObject<HTMLElement | null>
  /** Shows the routing tab (where the inline mapping editor lives). */
  showRoutingTab: () => void
}) {
  const { form, mappingSync, anchorRef, showRoutingTab } = options
  const { syncChange, syncModels, rebase, syncEnabled } = mappingSync
  const [batch, setBatch] = useState<{
    source: ModelMappingBatchSource
  } | null>(null)
  const [panelOpen, setPanelOpen] = useState(false)
  const [draftRequest, setDraftRequest] =
    useState<ModelMappingDraftRequest | null>(null)
  const draftTokenRef = useRef(0)
  const [viewportWide, setViewportWide] = useState(isWideViewport)

  useEffect(() => {
    const update = () => setViewportWide(isWideViewport())
    window.addEventListener('resize', update)
    return () => window.removeEventListener('resize', update)
  }, [])

  const placement = useRedirectPanelPlacement(
    anchorRef,
    panelOpen && viewportWide,
    'right'
  )
  const panelActive = panelOpen && viewportWide && placement !== null

  const openBatch = useCallback(
    (source: ModelMappingBatchSource = 'channel') => setBatch({ source }),
    []
  )
  const closeBatch = useCallback(() => setBatch(null), [])

  /** Merges pairs into the mapping; with `sync`, applies them to the models. */
  const applyMappingPairs = useCallback(
    (pairs: readonly ModelMappingPair[], sync: boolean) => {
      const current = form.getValues('model_mapping') || ''
      const merged = mergeModelMappingPairs(current, pairs)
      if (merged === null) return false
      form.setValue('model_mapping', merged, { shouldDirty: true })
      if (sync) syncChange(current, merged)
      return true
    },
    [form, syncChange]
  )

  const applyBatch = useCallback(
    (result: ModelMappingBatchResult) =>
      applyMappingPairs(result.pairs, result.syncModels),
    [applyMappingPairs]
  )

  const openPanel = useCallback(() => {
    // Mappings already present count as synced, so opening the panel never
    // rewrites the model list on its own.
    rebase(
      form.getValues('model_mapping') || '',
      form.getValues('models') || ''
    )
    setPanelOpen(true)
  }, [form, rebase])

  const closePanel = useCallback(() => setPanelOpen(false), [])

  const raiseDraft = useCallback(
    (from: string, to: string, focus?: 'from' | 'to') => {
      draftTokenRef.current += 1
      setDraftRequest({ from, to, focus, token: draftTokenRef.current })
    },
    []
  )

  const clearDraftRequest = useCallback(() => setDraftRequest(null), [])

  /**
   * Opens a mapping row for a model picked elsewhere, in the panel when it is
   * open, otherwise on the routing tab. Drafts are saved once both names are set.
   */
  const requestMappingDraft = useCallback(
    (from: string, to: string) => {
      if (!(panelOpen && viewportWide)) showRoutingTab()
      raiseDraft(from, to)
    },
    [panelOpen, viewportWide, showRoutingTab, raiseDraft]
  )

  /** Starts a redirect for a fetched upstream model without guessing a name. */
  const redirectFetchedModel = useCallback(
    (model: string) => {
      if (!isWideViewport()) {
        showRoutingTab()
        raiseDraft('', model)
        return
      }
      if (!panelOpen) openPanel()
      raiseDraft('', model, 'from')
    },
    [panelOpen, openPanel, showRoutingTab, raiseDraft]
  )

  const setPanelMapping = useCallback(
    (value: string) =>
      form.setValue('model_mapping', value, { shouldDirty: true }),
    [form]
  )

  /** A settled edit in the panel; syncs the model list when switched on. */
  const commitPanelMapping = useCallback(
    (value: string) => {
      if (syncEnabled) syncModels(value)
    },
    [syncEnabled, syncModels]
  )

  /** Closes everything; used when the drawer closes or loads another channel. */
  const reset = useCallback(() => {
    setBatch(null)
    setPanelOpen(false)
    setDraftRequest(null)
  }, [])

  return {
    batch,
    openBatch,
    closeBatch,
    applyMappingPairs,
    applyBatch,
    viewportWide,
    panelOpen,
    panelActive,
    placement,
    openPanel,
    closePanel,
    draftRequest,
    clearDraftRequest,
    requestMappingDraft,
    redirectFetchedModel,
    setPanelMapping,
    commitPanelMapping,
    reset,
  }
}

export type ModelRedirectWorkbench = ReturnType<
  typeof useModelRedirectWorkbench
>
