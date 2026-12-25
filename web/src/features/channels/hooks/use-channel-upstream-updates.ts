import { useRef, useState, useCallback } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { api, CALLER_HANDLED_REQUEST_CONFIG } from '@/lib/api'
import { normalizeModelList } from '../lib/upstream-update-utils'

const UPSTREAM_UPDATE_REQUEST_CONFIG = {
  ...CALLER_HANDLED_REQUEST_CONFIG,
  skipErrorHandler: true,
}

type UpstreamUpdateChannel = { id: number; name?: string }

export type UpstreamUpdateResult = {
  addedModels: string[]
  removedModels: string[]
  remainingModels: string[]
  remainingRemoveModels: string[]
}

function getRequestErrorMessage(error: unknown, fallback: string): string {
  const err = error as {
    response?: { data?: { message?: string } }
    message?: string
  }
  return err?.response?.data?.message || err?.message || fallback
}

export function useChannelUpstreamUpdates(refresh: () => Promise<void>) {
  const { t } = useTranslation()

  const [showModal, setShowModal] = useState(false)
  const [channel, setChannel] = useState<UpstreamUpdateChannel | null>(null)
  const [addModels, setAddModels] = useState<string[]>([])
  const [removeModels, setRemoveModels] = useState<string[]>([])
  const [preferredTab, setPreferredTab] = useState<'add' | 'remove'>('add')
  const [applyLoading, setApplyLoading] = useState(false)
  const [detectLoading, setDetectLoading] = useState(false)
  const [detectError, setDetectError] = useState<string | null>(null)
  const [applyError, setApplyError] = useState<string | null>(null)
  const [result, setResult] = useState<UpstreamUpdateResult | null>(null)
  // Bumped for every new preview so the dialog remounts with fresh selections.
  const [previewVersion, setPreviewVersion] = useState(0)
  const [detectAllLoading, setDetectAllLoading] = useState(false)
  const [applyAllLoading, setApplyAllLoading] = useState(false)
  const [batchPreview, setBatchPreview] = useState<{
    preview_hash: string
    changes: Array<{
      id: number
      name: string
      group: string
      add: string[] | null
      remove: string[] | null
      blocked: string[] | null
    }>
  } | null>(null)

  const applyRef = useRef(false)
  const previewRequestRef = useRef(0)
  const detectAllRef = useRef(false)
  const applyAllRef = useRef(false)

  // Opens a preview of the pending changes cached in the channel settings.
  const openModal = useCallback(
    (
      record: UpstreamUpdateChannel | null,
      pendingAdd: string[] = [],
      pendingRemove: string[] = [],
      tab: 'add' | 'remove' = 'add'
    ) => {
      if (applyRef.current || !record?.id) return
      previewRequestRef.current += 1
      setPreviewVersion((version) => version + 1)
      setDetectLoading(false)
      setDetectError(null)
      setApplyError(null)
      setResult(null)
      setChannel(record)
      setAddModels(normalizeModelList(pendingAdd))
      setRemoveModels(normalizeModelList(pendingRemove))
      setPreferredTab(tab)
      setShowModal(true)
    },
    []
  )

  const closeModal = useCallback(() => {
    if (applyRef.current) return
    previewRequestRef.current += 1
    setDetectLoading(false)
    setDetectError(null)
    setApplyError(null)
    setResult(null)
    setShowModal(false)
    setChannel(null)
    setAddModels([])
    setRemoveModels([])
    setPreferredTab('add')
  }, [])

  // Applies only the selected models. Unselected models stay pending and are
  // not ignored, so they show up again in the next preview.
  const applyUpdates = useCallback(
    async ({
      addModels: selectedAdd = [],
      removeModels: selectedRemove = [],
    }: {
      addModels?: string[]
      removeModels?: string[]
    } = {}) => {
      if (
        applyRef.current ||
        detectLoading ||
        detectError ||
        applyError ||
        result ||
        !channel?.id
      ) {
        return
      }
      const normSelectedAdd = normalizeModelList(selectedAdd).filter((model) =>
        addModels.includes(model)
      )
      const normSelectedRemove = normalizeModelList(selectedRemove).filter(
        (model) => removeModels.includes(model)
      )
      if (!normSelectedAdd.length && !normSelectedRemove.length) return
      applyRef.current = true
      setApplyLoading(true)
      try {
        const res = await api.post(
          '/api/channel/upstream_updates/apply',
          {
            id: channel.id,
            confirmed: true,
            add_models: normSelectedAdd,
            ignore_models: [],
            remove_models: normSelectedRemove,
          },
          UPSTREAM_UPDATE_REQUEST_CONFIG
        )
        const { success, message, data } = res.data || {}
        if (!success || !data) {
          const errorMessage =
            res.data?.reason === 'missing_configuration'
              ? t(
                  'Configure pricing and channel groups before enabling these models.'
                ) +
                ' ' +
                (res.data?.models || []).join(', ')
              : message || t('Operation failed')
          setApplyError(errorMessage)
          toast.error(errorMessage)
          return
        }
        setResult({
          addedModels: normalizeModelList(data.added_models ?? []),
          removedModels: normalizeModelList(data.removed_models ?? []),
          remainingModels: normalizeModelList(data.remaining_models ?? []),
          remainingRemoveModels: normalizeModelList(
            data.remaining_remove_models ?? []
          ),
        })
      } catch (e: unknown) {
        const errorMessage = getRequestErrorMessage(e, t('Operation failed'))
        setApplyError(errorMessage)
        toast.error(errorMessage)
      } finally {
        applyRef.current = false
        setApplyLoading(false)
      }
      // A list refresh failure must not turn a successful update into a failed one.
      void refresh().catch(() => undefined)
    },
    [
      channel,
      addModels,
      removeModels,
      detectLoading,
      detectError,
      applyError,
      result,
      refresh,
      t,
    ]
  )

  const applyAllUpdates = useCallback(
    async (confirm = false) => {
      if (confirm && !batchPreview?.preview_hash) return
      if (applyAllRef.current) return
      applyAllRef.current = true
      setApplyAllLoading(true)
      try {
        const res = await api.post(
          '/api/channel/upstream_updates/apply_all',
          confirm
            ? { confirmed: true, preview_hash: batchPreview?.preview_hash }
            : {},
          UPSTREAM_UPDATE_REQUEST_CONFIG
        )
        const { success, message, data } = res.data || {}
        if (!success) {
          setBatchPreview(null)
          toast.error(
            res.data?.reason === 'stale_preview'
              ? t('The preview has changed. Refresh and review it again.')
              : message || t('Batch processing failed')
          )
          return
        }
        if (!confirm) {
          if (!data?.changes?.length) toast.info(t('No changes'))
          else setBatchPreview(data)
          return
        }
        setBatchPreview(null)

        toast.success(
          t(
            'Batch upstream model updates applied: {{channels}} channels, {{added}} added, {{removed}} removed, {{fails}} failed',
            {
              channels: data?.processed_channels || 0,
              added: data?.added_models || 0,
              removed: data?.removed_models || 0,
              fails: (data?.failed_channel_ids || []).length,
            }
          )
        )
        await refresh()
      } catch (e: unknown) {
        toast.error(getRequestErrorMessage(e, t('Batch processing failed')))
      } finally {
        applyAllRef.current = false
        setApplyAllLoading(false)
      }
    },
    [refresh, t, batchPreview]
  )

  // Detects upstream changes and shows them as a preview; channel models only
  // change after the user confirms the selected changes.
  const detectChannelUpdates = useCallback(
    async (ch: UpstreamUpdateChannel | null) => {
      if (applyRef.current || !ch?.id) return
      const requestId = ++previewRequestRef.current
      setChannel(ch)
      setShowModal(true)
      setDetectLoading(true)
      setDetectError(null)
      setApplyError(null)
      setResult(null)
      setAddModels([])
      setRemoveModels([])
      try {
        const res = await api.post(
          '/api/channel/upstream_updates/detect',
          { id: ch.id },
          UPSTREAM_UPDATE_REQUEST_CONFIG
        )
        if (requestId !== previewRequestRef.current) return
        const { success, message, data } = res.data || {}
        if (!success || !data) {
          setDetectError(message || t('Detection failed'))
          return
        }
        const added = normalizeModelList(data.add_models ?? [])
        setAddModels(added)
        setRemoveModels(normalizeModelList(data.remove_models ?? []))
        setPreferredTab(added.length ? 'add' : 'remove')
        setPreviewVersion((version) => version + 1)
        // Detection stores the pending lists; refresh the +N/-N badges.
        void refresh().catch(() => undefined)
      } catch (e: unknown) {
        if (requestId !== previewRequestRef.current) return
        setDetectError(getRequestErrorMessage(e, t('Detection failed')))
      } finally {
        if (requestId === previewRequestRef.current) setDetectLoading(false)
      }
    },
    [refresh, t]
  )

  const detectAllUpdates = useCallback(async () => {
    if (detectAllRef.current) return
    detectAllRef.current = true
    setDetectAllLoading(true)
    try {
      const res = await api.post(
        '/api/channel/upstream_updates/detect_all',
        {},
        UPSTREAM_UPDATE_REQUEST_CONFIG
      )
      const { success, message, data } = res.data || {}
      if (!success) {
        toast.error(message || t('Batch detection failed'))
        return
      }

      toast.success(
        t(
          'Batch detection complete: {{channels}} channels, {{add}} to add, {{remove}} to remove, {{fails}} failed',
          {
            channels: data?.processed_channels || 0,
            add: data?.detected_add_models || 0,
            remove: data?.detected_remove_models || 0,
            fails: (data?.failed_channel_ids || []).length,
          }
        )
      )
      await refresh()
    } catch (e: unknown) {
      toast.error(getRequestErrorMessage(e, t('Batch detection failed')))
    } finally {
      detectAllRef.current = false
      setDetectAllLoading(false)
    }
  }, [refresh, t])

  return {
    showModal,
    channel,
    addModels,
    removeModels,
    preferredTab,
    applyLoading,
    detectLoading,
    detectError,
    applyError,
    result,
    previewVersion,
    detectAllLoading,
    applyAllLoading,
    batchPreview,
    setBatchPreview,
    openModal,
    closeModal,
    applyUpdates,
    applyAllUpdates,
    detectChannelUpdates,
    detectAllUpdates,
  }
}

export type ChannelUpstreamUpdateState = ReturnType<
  typeof useChannelUpstreamUpdates
>
