import { useEffect, useState, useMemo, useCallback, useRef } from 'react'
import { useForm, type FieldErrors } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { ArrowLeft, ChevronDown, Loader2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { getLobeIcon } from '@/lib/lobe-icon'
import { cn } from '@/lib/utils'
import { useCopyToClipboard } from '@/hooks/use-copy-to-clipboard'
import { useHiddenClickUnlock } from '@/hooks/use-hidden-click-unlock'
import { Button } from '@/components/ui/button'
import { Form } from '@/components/ui/form'
import {
  Sheet,
  SheetClose,
  SheetContent,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import { Tabs, TabsContent } from '@/components/ui/tabs'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import {
  SecureVerificationDialog,
  useSecureVerification,
  type SecurityProof,
} from '@/features/auth/secure-verification'
import {
  createChannel,
  getAllModels,
  getChannel,
  getChannelDefaultBaseURLs,
  getChannelKey,
  getGroups,
  getPrefillGroups,
  refreshCodexCredential,
  updateChannel,
} from '../../api'
import {
  CHANNEL_TYPE_OPTIONS,
  ERROR_MESSAGES,
  FIELD_PLACEHOLDERS,
  canManuallyFetchModels,
  SUCCESS_MESSAGES,
} from '../../constants'
import { useModelMappingSync } from '../../hooks/use-model-mapping-sync'
import { useModelRedirectWorkbench } from '../../hooks/use-model-redirect-workbench'
import {
  CHANNEL_FORM_DEFAULT_VALUES,
  channelFormSchema,
  channelsQueryKeys,
  type ChannelEditorSection,
  type ChannelFormValues,
  deduplicateKeys,
  firstInvalidField,
  getChannelTypeIcon,
  parseModelsString,
  formatModelsArray,
  getChannelEndpointSupport,
  routingPresetFixed,
  sectionOfField,
} from '../../lib'
import {
  cancelPendingChannelMutationConfirmations,
  createChannelKeyRequestGuard,
  executeChannelMutation,
  hydrateChannelMutation,
  loadUnlockedChannelKey,
  settlePendingConfirmation,
} from '../../lib/channel-mutation-workflow'
import {
  getModelMappingAliases,
  withRedirectHints,
} from '../../lib/model-mapping-aliases'
import type { Channel } from '../../types'
import { ChannelQuickOptions } from '../channel-quick-options'
import { useChannels } from '../channels-provider'
import {
  MissingModelsConfirmationDialog,
  type MissingModelsAction,
} from '../dialogs/missing-models-confirmation-dialog'
import { ParamOverrideEditorDialog } from '../dialogs/param-override-editor-dialog'
import {
  PassthroughWarningDialog,
  type PassthroughKind,
} from '../dialogs/passthrough-warning-dialog'
import { StatusCodeRiskDialog } from '../dialogs/status-code-risk-dialog'
import { ModelMappingBatchDialog } from '../model-mapping-batch-dialog'
import { ModelRedirectPanel } from '../model-redirect-panel'
import { ChannelEditorTabsList } from './channel-editor-tabs'
import { ChannelProviderPicker } from './channel-provider-picker'
import { ApiAccessSection } from './sections/api-access-section'
import { AuthenticationSection } from './sections/authentication-section'
import { BasicInfoSection } from './sections/basic-info-section'
import { ChannelRoutingSection } from './sections/channel-routing-section'
import { useModelMappingGuardrail } from './sections/model-mapping-guardrail'
import { ModelsSection } from './sections/models-section'
import {
  ConnectionExtraSection,
  InternalNotesSection,
  PriceSyncSection,
  UpstreamModelDetectionSection,
} from './sections/other-sections'
import {
  FieldPassthroughSection,
  OverrideRulesSection,
  RequestProcessingSection,
} from './sections/request-sections'
import {
  EndpointSupportSection,
  ModelMappingSection,
  RoutingResilienceSection,
  RoutingStrategySection,
} from './sections/routing-sections'
import {
  TaskContentDownloadSection,
  TaskPluginBindingSection,
} from './sections/task-content-sections'

type ChannelMutateDrawerProps = {
  open: boolean
  onOpenChange: (open: boolean) => void
  currentRow?: Channel | null
}

const TAB_CONTENT_CLASS = 'space-y-4 data-[state=inactive]:hidden sm:space-y-5'
// The drawer is up to 6xl wide; from lg the connection tab uses two columns.
const CONNECTION_GRID_CLASS = 'grid items-start gap-4 sm:gap-5 lg:grid-cols-2'
const CONNECTION_COLUMN_CLASS = 'min-w-0 space-y-4 sm:space-y-5'

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null
}

function isExpandedComboboxFocused(): boolean {
  const active = document.activeElement
  return (
    active instanceof HTMLElement &&
    active.getAttribute('role') === 'combobox' &&
    active.getAttribute('aria-expanded') === 'true'
  )
}

function getErrorMessage(error: unknown): string | undefined {
  if (error instanceof Error && typeof error.message === 'string') {
    return error.message
  }

  if (!isRecord(error)) return undefined

  const response = error.response
  if (isRecord(response)) {
    const data = response.data
    if (isRecord(data)) {
      const message = data.message
      if (typeof message === 'string') return message
    }
  }

  const message = error.message
  if (typeof message === 'string') return message
  return undefined
}

export function ChannelMutateDrawer({
  open,
  onOpenChange,
  currentRow,
}: ChannelMutateDrawerProps) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const { setOpen } = useChannels()
  const [isSubmitting, setIsSubmitting] = useState(false)
  const [typeReview, setTypeReview] = useState<{
    id: number
    from: number
    data: ChannelFormValues
  } | null>(null)
  const [channelKey, setChannelKey] = useState<string | null>(null)
  const [isChannelKeyLoading, setIsChannelKeyLoading] = useState(false)
  const channelKeyRequestGuardRef = useRef<ReturnType<
    typeof createChannelKeyRequestGuard
  > | null>(null)
  if (!channelKeyRequestGuardRef.current) {
    channelKeyRequestGuardRef.current = createChannelKeyRequestGuard()
  }
  const [isCodexCredentialRefreshing, setIsCodexCredentialRefreshing] =
    useState(false)
  const initialModelsRef = useRef<string[]>([])
  const initialModelMappingRef = useRef<string>('')
  const initialStatusCodeMappingRef = useRef<string>('')
  const initialStatusRef = useRef<number | undefined>(undefined)
  const [statusCodeRiskOpen, setStatusCodeRiskOpen] = useState(false)
  const [statusCodeRiskDetailItems, setStatusCodeRiskDetailItems] = useState<
    string[]
  >([])
  const statusCodeRiskResolveRef = useRef<
    ((confirmed: boolean) => void) | null
  >(null)
  const [missingModelsDialogOpen, setMissingModelsDialogOpen] = useState(false)
  const [missingModelsList, setMissingModelsList] = useState<string[]>([])
  const missingModelsResolveRef = useRef<
    ((action: MissingModelsAction) => void) | null
  >(null)
  const [paramOverrideEditorOpen, setParamOverrideEditorOpen] = useState(false)
  // One passthrough confirmation for every control that turns passthrough on
  // (quick options, Request Processing, the header passthrough template).
  const [passthroughWarningKind, setPassthroughWarningKind] =
    useState<PassthroughKind | null>(null)
  const passthroughWarningResolveRef = useRef<
    ((confirmed: boolean) => void) | null
  >(null)
  // Tabs: the active one, the ones already rendered (a tab renders on its
  // first visit and then stays mounted), and a field to focus after a jump.
  const [activeSection, setActiveSection] =
    useState<ChannelEditorSection>('connection')
  const [visitedSections, setVisitedSections] = useState<
    ReadonlySet<ChannelEditorSection>
  >(() => new Set(['connection']))
  const [pendingFocusField, setPendingFocusField] = useState<
    keyof ChannelFormValues | null
  >(null)
  const scrollAreaRef = useRef<HTMLDivElement | null>(null)
  // Which channel the form currently holds ('create' or 'edit:<id>'). The
  // editor renders only once the form holds the channel being opened, so no
  // control mounts with placeholder values that the hydration then replaces.
  const [hydratedFor, setHydratedFor] = useState<string | null>(null)

  const isEditing = Boolean(currentRow)
  const channelId = currentRow?.id ?? null
  const channelKeyOwnerId = open ? channelId : null
  channelKeyRequestGuardRef.current.setOwner(channelKeyOwnerId)
  const formKey = isEditing ? `edit:${channelId}` : 'create'

  // Provider picker: a new channel starts in it; an existing one opens it
  // from the header. `providerChosen` is false until a new channel has a type.
  const [choosingProvider, setChoosingProvider] = useState(!isEditing)
  const [providerChosen, setProviderChosen] = useState(isEditing)
  const showProviderPicker = choosingProvider
  const providerButtonRef = useRef<HTMLButtonElement | null>(null)
  const wasShowingProviderPicker = useRef(showProviderPicker)

  useEffect(() => {
    setChoosingProvider(formKey === 'create')
    setProviderChosen(formKey !== 'create')
  }, [open, formKey])

  // Back from the picker: return focus to the control that opened it.
  useEffect(() => {
    if (open && wasShowingProviderPicker.current && !showProviderPicker) {
      providerButtonRef.current?.focus({ preventScroll: true })
    }
    wasShowingProviderPicker.current = showProviderPicker
  }, [open, showProviderPicker])

  const cancelPendingConfirmations = useCallback(() => {
    cancelPendingChannelMutationConfirmations(
      missingModelsResolveRef,
      statusCodeRiskResolveRef
    )
    settlePendingConfirmation(passthroughWarningResolveRef, false)
    setMissingModelsDialogOpen(false)
    setMissingModelsList([])
    setStatusCodeRiskOpen(false)
    setStatusCodeRiskDetailItems([])
    setPassthroughWarningKind(null)
  }, [])

  const confirmEnablePassthrough = useCallback(
    (kind: PassthroughKind): Promise<boolean> =>
      new Promise((resolve) => {
        settlePendingConfirmation(passthroughWarningResolveRef, false)
        passthroughWarningResolveRef.current = resolve
        setPassthroughWarningKind(kind)
      }),
    []
  )

  const handlePassthroughWarningAction = useCallback((confirmed: boolean) => {
    setPassthroughWarningKind(null)
    settlePendingConfirmation(passthroughWarningResolveRef, confirmed)
  }, [])

  // Fetch channel details if editing
  const {
    data: channelData,
    isError: isChannelLoadError,
    refetch: refetchChannel,
  } = useQuery({
    queryKey: channelsQueryKeys.detail(currentRow?.id || 0),
    queryFn: () => getChannel(currentRow!.id),
    enabled: isEditing && Boolean(currentRow?.id),
  })

  // Built-in default base URLs, shown as base URL placeholders
  const { data: defaultBaseURLs } = useQuery({
    queryKey: channelsQueryKeys.defaultBaseURLs(),
    queryFn: getChannelDefaultBaseURLs,
    enabled: open,
    staleTime: 5 * 60 * 1000,
  })

  // Fetch available groups
  const { data: groupsData, isLoading: isLoadingGroups } = useQuery({
    queryKey: ['groups'],
    queryFn: getGroups,
  })

  // Fetch all available models
  const { data: allModelsData } = useQuery({
    queryKey: ['channel_models'],
    queryFn: getAllModels,
  })

  // Fetch prefill model groups
  const { data: prefillGroupsData } = useQuery({
    queryKey: ['prefill_groups', 'model'],
    queryFn: () => getPrefillGroups('model'),
  })

  const { copyToClipboard } = useCopyToClipboard()

  const {
    open: verificationOpen,
    methods: verificationMethods,
    state: verificationState,
    executeVerification,
    startVerification,
    cancel: cancelVerification,
    setCode: setVerificationCode,
    switchMethod: switchVerificationMethod,
  } = useSecureVerification()

  useEffect(() => {
    if (!open) {
      cancelPendingConfirmations()
    }
    setChannelKey(null)
    setIsChannelKeyLoading(false)
  }, [open, channelId, cancelPendingConfirmations])

  // Check if this is a multi-key channel
  const isMultiKeyChannel =
    isEditing && channelData?.data?.channel_info?.is_multi_key === true

  // Form setup
  const form = useForm<ChannelFormValues>({
    resolver: zodResolver(channelFormSchema),
    defaultValues: CHANNEL_FORM_DEFAULT_VALUES,
  })
  // Model-list sync for redirects (off by default; see the hook).
  const mappingSync = useModelMappingSync(form)
  const { resetTo: resetMappingSync } = mappingSync
  // Redirect workbench: batch mapping dialog, floating redirect panel.
  const formRef = useRef<HTMLFormElement | null>(null)
  const showRoutingTab = useCallback(() => {
    setVisitedSections((visited) =>
      visited.has('routing') ? visited : new Set([...visited, 'routing'])
    )
    setActiveSection('routing')
  }, [])
  const workbench = useModelRedirectWorkbench({
    form,
    mappingSync,
    anchorRef: formRef,
    showRoutingTab,
  })
  const { reset: resetWorkbench } = workbench

  // Watch form values used by the container
  const multiKeyMode = form.watch('multi_key_mode')
  const currentGroups = form.watch('group')
  const currentType = form.watch('type')
  const currentRouting = form.watch('channel_routing')
  const endpointSupport = useMemo(
    () => getChannelEndpointSupport(currentType, currentRouting),
    [currentType, currentRouting]
  )
  const currentBaseUrl = form.watch('base_url')
  const baseUrlPlaceholder =
    defaultBaseURLs?.[currentType] || t(FIELD_PLACEHOLDERS.BASE_URL)
  const currentModels = form.watch('models')
  const currentModelMapping = form.watch('model_mapping')
  const {
    unlocked: doubaoApiEditUnlocked,
    handleClick: handleApiConfigSecretClick,
    reset: resetDoubaoApiUnlock,
  } = useHiddenClickUnlock({
    requiredClicks: 10,
    disabled: currentType !== 45,
    onUnlock: () => {
      toast.info(t('Doubao custom API address editing unlocked'))
    },
  })

  useEffect(() => {
    if (!open) {
      resetDoubaoApiUnlock()
    }
  }, [open, resetDoubaoApiUnlock])

  // Helper computed values
  const isBatchMode =
    multiKeyMode === 'batch' || multiKeyMode === 'multi_to_single'

  // Get all models list
  const allModelsList = useMemo(
    () => allModelsData?.data?.map((model) => model.id).filter(Boolean) || [],
    [allModelsData]
  )

  // Get basic models for the current channel type
  const basicModels = useMemo(() => {
    if (!allModelsList.length) return []
    // Filter models based on common patterns for specific types
    if (currentType === 1) {
      return allModelsList.filter(
        (model) => model.startsWith('gpt-') || model.startsWith('text-')
      )
    }
    return allModelsList
  }, [allModelsList, currentType])

  // Get prefill groups
  const prefillGroups = useMemo(
    () => prefillGroupsData?.data || [],
    [prefillGroupsData]
  )

  // Transform groups to multi-select options
  const groupOptions = useMemo(() => {
    if (!groupsData?.data) return []
    const allGroups = new Set([...groupsData.data, ...(currentGroups || [])])
    return Array.from(allGroups).map((group) => ({
      value: group,
      label: group,
    }))
  }, [groupsData, currentGroups])

  // Parse current models as array
  const currentModelsArray = useMemo(
    () => parseModelsString(currentModels),
    [currentModels]
  )

  // Models the channel was opened with (same as the hydration baseline)
  const savedModels = channelData?.data?.models
  const baselineModels = useMemo(
    () => (isEditing ? parseModelsString(savedModels || '') : []),
    [isEditing, savedModels]
  )

  const currentTypeLabel = useMemo(
    () =>
      CHANNEL_TYPE_OPTIONS.find((option) => option.value === currentType)
        ?.label || `#${currentType}`,
    [currentType]
  )

  // Transform models to multi-select options
  const modelOptions = useMemo(() => {
    const allModels = new Set([...allModelsList, ...currentModelsArray])
    return Array.from(allModels).map((model) => ({
      value: model,
      label: model,
    }))
  }, [allModelsList, currentModelsArray])

  // Redirect lookups from the mapping: hints on redirected request names in
  // the models picker, alias badges on fetched upstream models.
  const mappingAliases = useMemo(
    () => getModelMappingAliases(currentModelMapping),
    [currentModelMapping]
  )
  const hintedModelOptions = useMemo(
    () =>
      withRedirectHints(modelOptions, mappingAliases.targetBySource, (target) =>
        t('Redirects to {{model}}', { model: target })
      ),
    [modelOptions, mappingAliases, t]
  )

  // Upstream models from the last successful fetch in the models section.
  const [upstreamModels, setUpstreamModels] = useState<string[]>([])

  // Upstream names offered by the mapping editor: known models plus the
  // fetched upstream list.
  const mappingTargetOptions = useMemo(
    () =>
      Array.from(
        new Set([
          ...modelOptions.map((option) => option.value),
          ...upstreamModels,
        ])
      ),
    [modelOptions, upstreamModels]
  )

  // Batch mapping starts from the upstream list when one was fetched.
  const { openBatch, requestMappingDraft } = workbench
  const openBatchRedirect = useMemo(
    () =>
      currentModelsArray.length > 0 || upstreamModels.length > 0
        ? () => openBatch(upstreamModels.length > 0 ? 'upstream' : 'channel')
        : undefined,
    [currentModelsArray.length, upstreamModels.length, openBatch]
  )
  // A channel model picked in the configure dialog becomes the request name.
  const redirectConfiguredModel = useCallback(
    (model: string) => requestMappingDraft(model, ''),
    [requestMappingDraft]
  )

  const modelMappingGuardrail = useModelMappingGuardrail(
    currentModelMapping,
    currentModelsArray
  )

  const resetSections = useCallback(() => {
    setActiveSection('connection')
    setVisitedSections(new Set(['connection']))
    setPendingFocusField(null)
    resetWorkbench()
  }, [resetWorkbench])

  // Load channel data into form when editing
  useEffect(() => {
    if (isEditing && channelData?.data) {
      const hydration = hydrateChannelMutation(channelData.data)
      form.reset(hydration.formValues)
      initialModelsRef.current = hydration.baseline.models
      initialModelMappingRef.current = hydration.baseline.modelMapping
      initialStatusCodeMappingRef.current = hydration.baseline.statusCodeMapping
      initialStatusRef.current = hydration.baseline.status
      resetMappingSync(hydration.redirectSync)
      setHydratedFor(`edit:${channelData.data.id}`)
    } else if (!isEditing) {
      const hydration = hydrateChannelMutation()
      form.reset(hydration.formValues)
      initialModelsRef.current = hydration.baseline.models
      initialModelMappingRef.current = hydration.baseline.modelMapping
      initialStatusCodeMappingRef.current = hydration.baseline.statusCodeMapping
      initialStatusRef.current = hydration.baseline.status
      resetMappingSync(hydration.redirectSync)
      setHydratedFor('create')
    }
  }, [isEditing, channelData, form, resetMappingSync])

  // A different channel (or a fresh create) starts on the first tab.
  useEffect(() => {
    resetSections()
  }, [formKey, resetSections])

  const isFormReady = hydratedFor === formKey

  const selectProvider = useCallback(
    (type: number) => {
      if (!Number.isSafeInteger(type) || type <= 0) return
      if (type !== form.getValues('type')) {
        form.setValue('type', type, { shouldDirty: true })
      }
      // A new channel without a name is named after its first provider.
      if (!isEditing && !providerChosen && !form.getValues('name').trim()) {
        const label = CHANNEL_TYPE_OPTIONS.find(
          (option) => option.value === type
        )?.label
        form.setValue('name', label ? t(label) : `#${type}`)
      }
      setProviderChosen(true)
      setChoosingProvider(false)
    },
    [form, isEditing, providerChosen, t]
  )

  // Handle type change - set default values for specific types
  useEffect(() => {
    if (isEditing) return // Don't auto-set defaults when editing

    // Type 45 (VolcEngine) - set default base_url
    if (currentType === 45) {
      const currentBaseUrlValue = form.getValues('base_url')
      if (!currentBaseUrlValue || currentBaseUrlValue === '') {
        form.setValue('base_url', 'https://ark.cn-beijing.volces.com')
      }
    }

    // Type 18 (Xunfei) - set default other (version)
    if (currentType === 18) {
      const currentOther = form.getValues('other')
      if (!currentOther || currentOther === '') {
        form.setValue('other', 'v2.1')
      }
    }
  }, [currentType, isEditing, form])

  // Validate base_url - warn if it ends with /v1
  useEffect(() => {
    if (!currentBaseUrl || !currentBaseUrl.endsWith('/v1')) return

    // Show warning toast
    const timer = setTimeout(() => {
      toast.warning(
        t(
          'Warning: Base URL should not end with /v1. New API will handle it automatically. This may cause request failures.'
        ),
        { duration: 5000 }
      )
    }, 500)

    return () => clearTimeout(timer)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [currentBaseUrl])

  const selectSection = useCallback((value: string) => {
    const section = value as ChannelEditorSection
    setVisitedSections((visited) =>
      visited.has(section) ? visited : new Set([...visited, section])
    )
    setActiveSection(section)
    scrollAreaRef.current?.scrollTo?.({ top: 0 })
  }, [])

  // Show the tab that owns `field` and focus the field once it is rendered.
  const jumpToField = useCallback(
    (field: keyof ChannelFormValues) => {
      selectSection(sectionOfField(field))
      setPendingFocusField(field)
    },
    [selectSection]
  )

  useEffect(() => {
    if (!pendingFocusField) return
    if (sectionOfField(pendingFocusField) !== activeSection) return
    const field = pendingFocusField
    const timer = setTimeout(() => {
      try {
        form.setFocus(field)
      } catch {
        /* controls without a focusable ref (e.g. multi-selects) */
      }
    }, 0)
    setPendingFocusField(null)
    return () => clearTimeout(timer)
  }, [pendingFocusField, activeSection, form])

  const handleInvalid = useCallback(
    (errors: FieldErrors<ChannelFormValues>) => {
      const field = firstInvalidField(errors)
      if (!field) return
      // The raw JSON carriers have no control of their own to show the error.
      if (field === 'setting' || field === 'settings') {
        toast.error(`${field}: ${t(String(errors[field]?.message ?? ''))}`)
      }
      jumpToField(field)
    },
    [jumpToField, t]
  )

  // Handle key deduplication
  const handleDeduplicateKeys = () => {
    const currentKey = form.getValues('key')
    if (!currentKey || currentKey.trim() === '') {
      toast.info(t('Please enter keys first'))
      return
    }

    const result = deduplicateKeys(currentKey)

    if (result.removedCount === 0) {
      toast.info(t('No duplicate keys found'))
    } else {
      form.setValue('key', result.deduplicatedText)
      toast.success(
        t(
          'Removed {{removed}} duplicate key(s). Before: {{before}}, After: {{after}}',
          {
            removed: result.removedCount,
            before: result.beforeCount,
            after: result.afterCount,
          }
        )
      )
    }
  }

  const fetchChannelKey = useCallback(
    async (proof?: SecurityProof) => {
      if (!channelId) return ''

      const requestScope = channelKeyRequestGuardRef.current!.begin(channelId)
      if (!requestScope.isCurrent()) return ''

      setIsChannelKeyLoading(true)
      try {
        const keyValue = await loadUnlockedChannelKey(channelId, (id) =>
          getChannelKey(id, proof?.proof_token)
        )
        if (!requestScope.isCurrent()) return ''
        setChannelKey(keyValue)
        toast.success(t('Channel key unlocked'))
        return keyValue
      } catch (error) {
        if (!requestScope.isCurrent()) return ''
        throw error
      } finally {
        if (requestScope.isCurrent()) {
          setIsChannelKeyLoading(false)
        }
      }
    },
    [channelId, t]
  )

  const handleRevealKey = useCallback(async () => {
    if (!channelId) return

    try {
      await startVerification(fetchChannelKey, {
        operation: {
          scope: 'channel.key.read',
          context: { channel_id: channelId },
        },
        preferredMethod: 'passkey',
        title: 'Verify to view channel key',
        description:
          'Use Passkey or 2FA to confirm your identity before revealing this channel key.',
      })
    } catch (error) {
      if (error instanceof Error) {
        toast.error(error.message)
      }
    }
  }, [channelId, startVerification, fetchChannelKey])

  const handleCopyChannelKey = useCallback(async () => {
    if (channelKey) {
      await copyToClipboard(channelKey)
    }
  }, [channelKey, copyToClipboard])

  const handleRefreshCodexCredential = useCallback(async () => {
    if (!channelId) return
    setIsCodexCredentialRefreshing(true)
    try {
      const res = await refreshCodexCredential(channelId)
      if (!res.success) {
        throw new Error(res.message || 'Failed to refresh credential')
      }
      toast.success(t('Credential refreshed'))
      queryClient.invalidateQueries({
        queryKey: channelsQueryKeys.detail(channelId),
      })
    } catch (error) {
      toast.error(error instanceof Error ? error.message : t('Refresh failed'))
    } finally {
      setIsCodexCredentialRefreshing(false)
    }
  }, [channelId, queryClient, t])

  // Unified function to update models
  const updateModels = useCallback(
    (newModels: string[], merge: boolean = false) => {
      const finalModels = merge
        ? formatModelsArray([...currentModelsArray, ...newModels])
        : formatModelsArray(newModels)
      form.setValue('models', finalModels)
      return newModels.length
    },
    [currentModelsArray, form]
  )

  // Handle model operations
  const handleFillRelatedModels = useCallback(() => {
    if (!basicModels.length) {
      toast.info(t('No related models available for this channel type'))
      return
    }
    updateModels(basicModels)
    toast.success(
      t('Filled {{count}} related model(s)', { count: basicModels.length })
    )
  }, [basicModels, updateModels, t])

  const handleFillAllModels = useCallback(() => {
    if (!allModelsList.length) {
      toast.info(t('No models available'))
      return
    }
    updateModels(allModelsList)
    toast.success(
      t('Filled {{count}} model(s)', { count: allModelsList.length })
    )
  }, [allModelsList, updateModels, t])

  const handleClearModels = useCallback(() => {
    form.setValue('models', '')
    toast.success(t('Cleared all models'))
  }, [form, t])

  const handleCopyModels = useCallback(async () => {
    const models = form.getValues('models')
    if (!models?.trim()) {
      toast.info(t('No models to copy'))
      return
    }
    await copyToClipboard(models)
  }, [form, copyToClipboard, t])

  // Handle adding prefill group models
  const handleAddPrefillGroup = useCallback(
    (group: { id: number; name: string; items: string | string[] }) => {
      try {
        const items = Array.isArray(group.items)
          ? group.items
          : JSON.parse(group.items)

        if (!Array.isArray(items)) {
          throw new Error('Invalid items format')
        }

        const count = updateModels(items, true)
        toast.success(
          t('Added {{count}} models from "{{name}}"', {
            count,
            name: group.name,
          })
        )
      } catch {
        toast.error(t('Failed to parse group items'))
      }
    },
    [updateModels, t]
  )

  // Handle model selection change from MultiSelect
  const handleModelsChange = useCallback(
    (selected: string[]) => {
      form.setValue('models', selected.join(','))
    },
    [form]
  )

  // Handle successful submission
  const handleSuccess = useCallback(() => {
    onOpenChange(false)
    setOpen(null)
  }, [onOpenChange, setOpen])

  // Show missing models confirmation dialog
  const confirmMissingModelMappings = useCallback(
    (missingModels: string[]): Promise<MissingModelsAction> => {
      return new Promise((resolve) => {
        setMissingModelsList(missingModels)
        setMissingModelsDialogOpen(true)
        missingModelsResolveRef.current = resolve
      })
    },
    []
  )

  // Handle missing models dialog action
  const handleMissingModelsAction = useCallback(
    (action: MissingModelsAction) => {
      setMissingModelsDialogOpen(false)
      settlePendingConfirmation(missingModelsResolveRef, action)
    },
    []
  )

  const confirmStatusCodeRisk = useCallback(
    (detailItems: string[]): Promise<boolean> =>
      new Promise((resolve) => {
        statusCodeRiskResolveRef.current = resolve
        setStatusCodeRiskDetailItems(detailItems)
        setStatusCodeRiskOpen(true)
      }),
    []
  )

  const handleStatusCodeRiskAction = useCallback((confirmed: boolean) => {
    setStatusCodeRiskOpen(false)
    setStatusCodeRiskDetailItems([])
    settlePendingConfirmation(statusCodeRiskResolveRef, confirmed)
  }, [])

  useEffect(
    () => () => cancelPendingConfirmations(),
    [cancelPendingConfirmations]
  )

  // Submit handler
  const onSubmit = useCallback(
    async (data: ChannelFormValues) => {
      const outcome = await executeChannelMutation(
        {
          formValues: data,
          baseline: {
            models: initialModelsRef.current,
            modelMapping: initialModelMappingRef.current,
            statusCodeMapping: initialStatusCodeMappingRef.current,
            status: initialStatusRef.current,
          },
          target:
            isEditing && currentRow
              ? {
                  kind: 'update',
                  channelId: currentRow.id,
                  isMultiKey: isMultiKeyChannel,
                }
              : { kind: 'create' },
        },
        {
          confirmMissingModels: confirmMissingModelMappings,
          confirmStatusCodeRisk,
          createChannel,
          updateChannel,
          refreshChannels: () => {
            void queryClient.invalidateQueries({
              queryKey: channelsQueryKeys.lists(),
            })
          },
          onModelsChanged: (models) => form.setValue('models', models),
          onRequestStateChange: setIsSubmitting,
        }
      )

      if (outcome.status === 'field-error') {
        form.setError(outcome.field, {
          type: 'manual',
          message: outcome.message,
        })
        jumpToField(outcome.field)
      } else if (
        outcome.status === 'validation-error' &&
        outcome.reason === 'invalid-status-code-mapping'
      ) {
        toast.error(
          t('Invalid status code mapping entries: {{entries}}', {
            entries: outcome.entries.join(', '),
          })
        )
        jumpToField(outcome.field)
      } else if (outcome.status === 'validation-error') {
        toast.error(t(outcome.message))
        jumpToField(outcome.field)
      } else if (outcome.status === 'rejected') {
        toast.error(
          outcome.message ||
            t(
              outcome.operation === 'update'
                ? ERROR_MESSAGES.UPDATE_FAILED
                : ERROR_MESSAGES.CREATE_FAILED
            )
        )
      } else if (outcome.status === 'request-error') {
        toast.error(
          getErrorMessage(outcome.error) ||
            t(
              outcome.operation === 'update'
                ? ERROR_MESSAGES.UPDATE_FAILED
                : ERROR_MESSAGES.CREATE_FAILED
            )
        )
      } else if (outcome.status === 'created') {
        toast.success(t(SUCCESS_MESSAGES.CREATED))
        handleSuccess()
      } else if (outcome.status === 'updated') {
        toast.success(t(SUCCESS_MESSAGES.UPDATED))
        handleSuccess()
      }
    },
    [
      isEditing,
      currentRow,
      isMultiKeyChannel,
      form,
      handleSuccess,
      confirmMissingModelMappings,
      confirmStatusCodeRisk,
      jumpToField,
      queryClient,
      t,
    ]
  )

  // Handle drawer close
  const handleOpenChange = useCallback(
    (v: boolean) => {
      onOpenChange(v)
      if (!v) {
        cancelPendingConfirmations()
        form.reset(CHANNEL_FORM_DEFAULT_VALUES)
        resetSections()
      }
    },
    [onOpenChange, form, cancelPendingConfirmations, resetSections]
  )

  // Routing (Advanced Custom routes included) is edited on the routing tab;
  // probing there acts on the saved channel and its stored type.
  const savedChannel = isEditing ? (channelData?.data ?? null) : null

  const renderEditor = () => {
    if (!isFormReady) {
      if (isEditing && isChannelLoadError) {
        return (
          <ErrorState
            title={t('Failed to load channel')}
            onRetry={() => void refetchChannel()}
          />
        )
      }
      return <LoadingState className='flex-1' />
    }

    return (
      <Tabs
        value={activeSection}
        onValueChange={selectSection}
        className='flex min-h-0 flex-1 flex-col gap-0'
      >
        <div className='border-b px-3 py-2 sm:px-4'>
          <ChannelEditorTabsList control={form.control} isEditing={isEditing} />
        </div>
        <div
          ref={scrollAreaRef}
          className='flex-1 overflow-y-auto px-3 py-3 pb-4 sm:px-4'
        >
          <TabsContent
            value='connection'
            forceMount
            className={TAB_CONTENT_CLASS}
          >
            {/* Two columns on wide screens: connection on the left, models
                and groups on the right; one column otherwise. */}
            <div className={CONNECTION_GRID_CLASS}>
              <div className={CONNECTION_COLUMN_CLASS}>
                <BasicInfoSection />
                <ApiAccessSection
                  baseUrlPlaceholder={baseUrlPlaceholder}
                  isBatchMode={isBatchMode}
                  doubaoApiEditUnlocked={doubaoApiEditUnlocked}
                  onApiConfigSecretClick={handleApiConfigSecretClick}
                  onOpenAdvancedCustom={showRoutingTab}
                />
                <AuthenticationSection
                  isEditing={isEditing}
                  isMultiKeyChannel={isMultiKeyChannel}
                  isBatchMode={isBatchMode}
                  channelId={channelId}
                  channelKey={channelKey}
                  isRevealingKey={
                    isChannelKeyLoading || verificationState.loading
                  }
                  onRevealKey={handleRevealKey}
                  onCopyKey={handleCopyChannelKey}
                  onDeduplicateKeys={handleDeduplicateKeys}
                  isCodexCredentialRefreshing={isCodexCredentialRefreshing}
                  onRefreshCodexCredential={handleRefreshCodexCredential}
                />
              </div>
              <div className={CONNECTION_COLUMN_CLASS}>
                <ModelsSection
                  modelOptions={hintedModelOptions}
                  selectedModels={currentModelsArray}
                  onModelsChange={handleModelsChange}
                  hasRelatedModels={basicModels.length > 0}
                  hasAnyModels={allModelsList.length > 0}
                  canFetchModels={canManuallyFetchModels(
                    currentType,
                    currentRouting
                  )}
                  prefillGroups={prefillGroups}
                  exposedTargetModels={
                    modelMappingGuardrail.exposedTargetModels
                  }
                  groupOptions={groupOptions}
                  isLoadingGroups={isLoadingGroups}
                  currentChannel={isEditing ? (currentRow ?? null) : null}
                  baselineModels={baselineModels}
                  isBatchMode={isBatchMode}
                  aliases={mappingAliases.aliasByTarget}
                  onRedirectModel={workbench.redirectFetchedModel}
                  onRedirectConfiguredModel={redirectConfiguredModel}
                  onUpstreamModelsChange={setUpstreamModels}
                  redirectPanel={
                    workbench.viewportWide
                      ? {
                          open: workbench.panelOpen,
                          onToggle: workbench.panelOpen
                            ? workbench.closePanel
                            : workbench.openPanel,
                        }
                      : undefined
                  }
                  onBatchRedirect={openBatchRedirect}
                  onEditMapping={showRoutingTab}
                  onFillRelatedModels={handleFillRelatedModels}
                  onFillAllModels={handleFillAllModels}
                  onClearModels={handleClearModels}
                  onCopyModels={handleCopyModels}
                  onAddPrefillGroup={handleAddPrefillGroup}
                />
              </div>
            </div>
          </TabsContent>

          <TabsContent value='routing' forceMount className={TAB_CONTENT_CLASS}>
            {visitedSections.has('routing') && (
              <>
                {/* vLLM / SGLang relay through their fixed route preset;
                    every other type edits its channel routing here. */}
                {currentType === 59 && (
                  <p className='text-muted-foreground text-sm'>
                    {t(
                      'After saving, open Sub2API in the channel menu to test and change protocols.'
                    )}
                  </p>
                )}
                {routingPresetFixed(currentType) ? (
                  <EndpointSupportSection
                    support={endpointSupport}
                    onEditRoutes={() => undefined}
                  />
                ) : (
                  <ChannelRoutingSection
                    channelId={savedChannel ? savedChannel.id : null}
                    savedType={savedChannel ? savedChannel.type : null}
                  />
                )}
                <ModelMappingSection
                  guardrail={modelMappingGuardrail}
                  disabled={isSubmitting}
                  sourceModelOptions={currentModelsArray}
                  targetModelOptions={mappingTargetOptions}
                  onAddMissingModels={(models) => updateModels(models, true)}
                  onViewModels={() => selectSection('connection')}
                  onBatchAdd={openBatchRedirect}
                  workbench={workbench}
                />
                <RoutingStrategySection />
                <RoutingResilienceSection channelId={channelId} />
              </>
            )}
          </TabsContent>

          <TabsContent value='request' forceMount className={TAB_CONTENT_CLASS}>
            {visitedSections.has('request') && (
              <>
                <OverrideRulesSection
                  disabled={isSubmitting}
                  onOpenParamOverrideEditor={() =>
                    setParamOverrideEditorOpen(true)
                  }
                  confirmEnablePassthrough={confirmEnablePassthrough}
                />
                <RequestProcessingSection
                  confirmEnablePassthrough={confirmEnablePassthrough}
                />
                <FieldPassthroughSection />
              </>
            )}
          </TabsContent>

          <TabsContent value='other' forceMount className={TAB_CONTENT_CLASS}>
            {visitedSections.has('other') && (
              <>
                <ConnectionExtraSection />
                <UpstreamModelDetectionSection />
                <PriceSyncSection />
                <TaskContentDownloadSection />
                <TaskPluginBindingSection channelId={channelId} />
                <InternalNotesSection />
              </>
            )}
          </TabsContent>
        </div>
      </Tabs>
    )
  }

  let description = isEditing
    ? t("Update channel configuration and click save when you're done.")
    : t('Add a new channel by providing the necessary information.')
  if (showProviderPicker) {
    description = providerChosen
      ? `${t('Current:')} ${t(currentTypeLabel)}`
      : t('Choose a provider to configure your channel.')
  }

  return (
    <>
      <Sheet open={open} onOpenChange={handleOpenChange}>
        <SheetContent
          className='flex h-dvh w-full flex-col gap-0 overflow-hidden p-0 sm:max-w-6xl'
          onEscapeKeyDown={(event) => {
            // Escape leaves the picker first when there is a form to go back
            // to (its search box is a cmdk combobox, so check this first).
            if (showProviderPicker) {
              if (providerChosen) {
                event.preventDefault()
                setChoosingProvider(false)
              }
              return
            }
            // Escape first closes an open suggestion list (mapping editor),
            // not the whole drawer with its unsaved edits.
            if (isExpandedComboboxFocused()) event.preventDefault()
          }}
        >
          <SheetHeader className='border-b px-4 py-3 pr-12 text-start sm:px-6 sm:py-4 sm:pr-14'>
            <div className='flex min-w-0 flex-wrap items-center gap-2 sm:gap-3'>
              <SheetTitle className='shrink-0'>
                {isEditing ? t('Edit Channel') : t('Create Channel')}
              </SheetTitle>
              {(!showProviderPicker || providerChosen) && (
                <Button
                  ref={providerButtonRef}
                  type='button'
                  variant='outline'
                  size='sm'
                  aria-label={
                    showProviderPicker
                      ? t('Back to configuration')
                      : `${t('Change provider')}: ${t(currentTypeLabel)}`
                  }
                  title={t(currentTypeLabel)}
                  className='min-w-0 shrink gap-2 sm:max-w-md'
                  disabled={isSubmitting || !isFormReady}
                  onClick={() => setChoosingProvider(!showProviderPicker)}
                >
                  {showProviderPicker ? (
                    <>
                      <ArrowLeft className='size-4' aria-hidden='true' />
                      <span className='shrink-0'>
                        {t('Back to configuration')}
                      </span>
                    </>
                  ) : (
                    <>
                      <span aria-hidden='true' className='shrink-0'>
                        {getLobeIcon(
                          `${getChannelTypeIcon(currentType)}.Color`,
                          16
                        )}
                      </span>
                      <span className='min-w-0 truncate'>
                        {t(currentTypeLabel)}
                      </span>
                      <span className='text-muted-foreground hidden shrink-0 font-normal sm:inline'>
                        {t('Change provider')}
                      </span>
                      <ChevronDown className='size-4' aria-hidden='true' />
                    </>
                  )}
                </Button>
              )}
            </div>
            <SheetDescription>{description}</SheetDescription>
            {!showProviderPicker && isFormReady && (
              <ChannelQuickOptions
                form={form}
                disabled={isSubmitting}
                className='pt-1'
                confirmEnablePassthrough={confirmEnablePassthrough}
              />
            )}
          </SheetHeader>

          {showProviderPicker && (
            <ChannelProviderPicker
              isCreating={!isEditing}
              currentType={providerChosen ? currentType : null}
              disabled={isSubmitting}
              onSelect={selectProvider}
            />
          )}

          <Form {...form}>
            <form
              ref={formRef}
              id='channel-form'
              // zod validates every field. Native constraints (min / max on a
              // number input) in a hidden tab would block the submit without
              // any visible message, so the browser does not validate.
              noValidate
              onSubmit={form.handleSubmit((data) => {
                if (isEditing && currentRow && currentRow.type !== data.type) {
                  setTypeReview({
                    id: currentRow.id,
                    from: currentRow.type,
                    data,
                  })
                  return
                }
                return onSubmit(data)
              }, handleInvalid)}
              hidden={showProviderPicker}
              className={cn(
                'flex min-h-0 flex-1 flex-col',
                showProviderPicker && 'hidden'
              )}
            >
              {renderEditor()}
            </form>
          </Form>

          <SheetFooter className='grid grid-cols-2 gap-2 border-t px-4 py-3 sm:flex sm:px-6 sm:py-4'>
            {showProviderPicker && providerChosen ? (
              <Button
                type='button'
                variant='outline'
                disabled={isSubmitting}
                onClick={() => setChoosingProvider(false)}
              >
                {t('Cancel')}
              </Button>
            ) : (
              <SheetClose asChild>
                <Button variant='outline' disabled={isSubmitting}>
                  {t('Cancel')}
                </Button>
              </SheetClose>
            )}
            {!showProviderPicker && (
              <Button
                form='channel-form'
                type='submit'
                disabled={isSubmitting || !isFormReady}
              >
                {isSubmitting && (
                  <Loader2 className='mr-2 h-4 w-4 animate-spin' />
                )}
                {isEditing ? t('Update Channel') : t('Save changes')}
              </Button>
            )}
          </SheetFooter>
          {/* Mounted inside the sheet so the modal treats it as its content. */}
          {isFormReady && workbench.panelActive && workbench.placement && (
            <ModelRedirectPanel
              defaultPosition={{
                x: workbench.placement.x,
                y: workbench.placement.y,
              }}
              width={workbench.placement.width}
              onClose={workbench.closePanel}
              mappingCount={modelMappingGuardrail.entries.length}
              mappingValue={currentModelMapping || ''}
              onMappingChange={workbench.setPanelMapping}
              onMappingCommit={workbench.commitPanelMapping}
              onBatchAdd={openBatchRedirect}
              syncModels={mappingSync.syncEnabled}
              onSyncModelsChange={mappingSync.setSyncEnabled}
              sourceModelOptions={currentModelsArray}
              targetModelOptions={mappingTargetOptions}
              draftRequest={workbench.draftRequest}
              onDraftRequestHandled={workbench.clearDraftRequest}
              disabled={isSubmitting}
            />
          )}
        </SheetContent>
      </Sheet>
      {typeReview && open && typeReview.id === currentRow?.id && (
        <ConfirmDialog
          open
          onOpenChange={(next) => {
            if (!next) setTypeReview(null)
          }}
          title={t('Confirm channel type change')}
          desc={t(
            'Review the affected models and groups before changing the channel type.'
          )}
          handleConfirm={async () => {
            setTypeReview(null)
            await onSubmit(typeReview.data)
          }}
          confirmText={t('Apply selected changes')}
          destructive
        >
          <div className='max-h-[45vh] space-y-2 overflow-auto text-sm break-all'>
            <strong>
              #{typeReview.id} {currentRow.name} · {typeReview.from} →{' '}
              {typeReview.data.type}
            </strong>
            <p>
              {t('Groups')} · {typeReview.data.group.join(', ')}
            </p>
            <p>
              {t('Models')} · {typeReview.data.models}
            </p>
          </div>
        </ConfirmDialog>
      )}

      {paramOverrideEditorOpen && (
        <ParamOverrideEditorDialog
          open={paramOverrideEditorOpen}
          value={form.watch('param_override') || ''}
          onOpenChange={setParamOverrideEditorOpen}
          onSave={(nextValue) => {
            form.setValue('param_override', nextValue, {
              shouldDirty: true,
              shouldValidate: true,
            })
          }}
        />
      )}

      {open && workbench.batch && (
        <ModelMappingBatchDialog
          open
          channelModels={currentModelsArray}
          upstreamModels={upstreamModels}
          initialSource={workbench.batch.source}
          defaultSyncModels={mappingSync.syncEnabled}
          onOpenChange={(nextOpen) => {
            if (!nextOpen) workbench.closeBatch()
          }}
          onApply={workbench.applyBatch}
        />
      )}

      <SecureVerificationDialog
        open={verificationOpen}
        onOpenChange={(open) => {
          if (!open) {
            cancelVerification()
          }
        }}
        // The server only offers 2FA or Passkey for channel keys.
        methods={verificationMethods}
        state={verificationState}
        onVerify={async (method, code) => {
          await executeVerification(method, code)
        }}
        onCancel={cancelVerification}
        onCodeChange={setVerificationCode}
        onMethodChange={switchVerificationMethod}
      />

      {/* Missing Models Confirmation Dialog */}
      <MissingModelsConfirmationDialog
        open={missingModelsDialogOpen}
        missingModels={missingModelsList}
        onConfirm={handleMissingModelsAction}
        onOpenChange={(nextOpen) => {
          if (!nextOpen) handleMissingModelsAction('cancel')
        }}
      />

      <StatusCodeRiskDialog
        open={statusCodeRiskOpen}
        onOpenChange={(v) => {
          if (!v) handleStatusCodeRiskAction(false)
        }}
        detailItems={statusCodeRiskDetailItems}
        onConfirm={() => handleStatusCodeRiskAction(true)}
      />

      <PassthroughWarningDialog
        open={passthroughWarningKind !== null}
        kind={passthroughWarningKind}
        onOpenChange={(v) => {
          if (!v) handlePassthroughWarningAction(false)
        }}
        handleConfirm={() => handlePassthroughWarningAction(true)}
      />
    </>
  )
}
