import { canManuallyFetchModels } from '../constants'
import type {
  Channel,
  FetchModelsPreviewParams,
  FetchModelsResponse,
} from '../types'
import { hasModelListRoute } from './advanced-custom'
import {
  CHANNEL_FORM_DEFAULT_VALUES,
  transformChannelToFormDefaults,
  transformFormDataToCreatePayload,
  transformFormDataToUpdatePayload,
  type ChannelFormValues,
} from './channel-form'
import {
  getModelMappingSyncBaseline,
  type ModelMappingSyncBaseline,
} from './model-mapping-sync'
import {
  findMissingModelsInMapping,
  formatModelsArray,
  hasModelConfigChanged,
  parseModelsString,
  validateModelMappingJson,
} from './model-mapping-validation'
import {
  collectInvalidStatusCodeEntries,
  collectNewDisallowedStatusCodeRedirects,
} from './status-code-risk-guard'

export type ChannelMutationBaseline = {
  models: string[]
  modelMapping: string
  statusCodeMapping: string
  // Status the form was opened with; an unchanged status is not sent so a
  // channel auto-disabled while the form was open is not re-enabled on save.
  status?: number
}

export type ChannelMutationHydration = {
  formValues: ChannelFormValues
  baseline: ChannelMutationBaseline
  /**
   * What the redirect model-list sync starts from for this channel (upstream
   * be5e3153d resets it whenever another channel is loaded).
   */
  redirectSync: ModelMappingSyncBaseline
}

function createDefaultFormValues(): ChannelFormValues {
  return {
    ...CHANNEL_FORM_DEFAULT_VALUES,
    group: [...CHANNEL_FORM_DEFAULT_VALUES.group],
    rate_limit: CHANNEL_FORM_DEFAULT_VALUES.rate_limit
      ? { ...CHANNEL_FORM_DEFAULT_VALUES.rate_limit }
      : undefined,
    risk_control_headers:
      CHANNEL_FORM_DEFAULT_VALUES.risk_control_headers?.map((rule) => ({
        ...rule,
      })) ?? [],
    error_filter_rules:
      CHANNEL_FORM_DEFAULT_VALUES.error_filter_rules?.map((rule) => ({
        ...rule,
      })) ?? [],
  }
}

export function hydrateChannelMutation(
  channel?: Channel | null
): ChannelMutationHydration {
  if (!channel) {
    return {
      formValues: createDefaultFormValues(),
      baseline: {
        models: [],
        modelMapping: '',
        statusCodeMapping: '',
      },
      redirectSync: { aliases: [], targets: [] },
    }
  }

  const formValues = transformChannelToFormDefaults(channel)
  return {
    formValues,
    baseline: {
      models: parseModelsString(channel.models || ''),
      modelMapping: channel.model_mapping || '',
      statusCodeMapping: channel.status_code_mapping || '',
      status: channel.status,
    },
    redirectSync: getModelMappingSyncBaseline(
      formValues.model_mapping || '',
      formValues.models || ''
    ),
  }
}

export type ChannelKeyResponse = {
  success: boolean
  message?: string
  data?: { key: string }
}

export type ChannelKeyRequestScope = {
  isCurrent: () => boolean
}

export type ChannelKeyRequestGuard = {
  setOwner: (channelId: number | null) => void
  begin: (channelId: number) => ChannelKeyRequestScope
}

export function createChannelKeyRequestGuard(): ChannelKeyRequestGuard {
  let ownerChannelId: number | null = null
  let sequence = 0

  return {
    setOwner(channelId) {
      if (ownerChannelId === channelId) return
      ownerChannelId = channelId
      sequence += 1
    },
    begin(channelId) {
      sequence += 1
      const requestSequence = sequence
      return {
        isCurrent: () =>
          ownerChannelId === channelId && requestSequence === sequence,
      }
    },
  }
}

export async function loadUnlockedChannelKey(
  channelId: number | null | undefined,
  loadChannelKey: (id: number) => Promise<ChannelKeyResponse>
): Promise<string> {
  if (!channelId) {
    throw new Error('Channel is not selected')
  }

  const response = await loadChannelKey(channelId)
  if (!response.success) {
    throw new Error(response.message || 'Failed to fetch channel key')
  }

  return response.data?.key ?? ''
}

type ModelDiscoveryFormValues = Pick<
  ChannelFormValues,
  'type' | 'key' | 'base_url' | 'channel_routing' | 'header_override' | 'proxy'
>

type ModelDiscoveryChannel = Pick<Channel, 'id' | 'type' | 'base_url'>

export type ModelDiscoveryBlockReason =
  | 'unsupported-channel'
  | 'create-key-required'
  | 'changed-connection-key-required'

/**
 * How models are discovered: `saved` lists the saved channel (editing with an
 * unchanged connection and no new key, GET /api/channel/fetch_models/:id),
 * `preview` sends unsaved edit values and `fetch` the values of a new channel
 * (both POST /api/channel/fetch_models).
 */
export type ModelDiscoveryRequest =
  | { kind: 'saved'; channelId: number }
  | { kind: 'preview'; request: FetchModelsPreviewParams }
  | { kind: 'fetch'; request: FetchModelsPreviewParams }

export type ModelDiscoveryPlan =
  | { kind: 'blocked'; reason: ModelDiscoveryBlockReason }
  | ModelDiscoveryRequest

export function planModelDiscovery(input: {
  formValues: ModelDiscoveryFormValues
  currentChannel?: ModelDiscoveryChannel | null
}): ModelDiscoveryPlan {
  const { formValues, currentChannel } = input
  const type = formValues.type
  // eflow: Custom channels list models through the model-list route of the
  // routing table being edited (the retired advanced_custom is not read).
  const routing = formValues.channel_routing?.trim() || ''

  if (!canManuallyFetchModels(type, routing)) {
    return { kind: 'blocked', reason: 'unsupported-channel' }
  }

  if (currentChannel) {
    const key = formValues.key?.trim() || ''
    const baseUrl = formValues.base_url?.trim() || ''
    const savedBaseUrl = currentChannel.base_url?.trim() || ''
    const connectionChanged =
      type !== currentChannel.type || baseUrl !== savedBaseUrl
    const routingPreview = type === 8 && hasModelListRoute(routing)

    if (connectionChanged && !key && !routingPreview) {
      return {
        kind: 'blocked',
        reason: 'changed-connection-key-required',
      }
    }

    const savedRoutingPreview = routingPreview && currentChannel.type === 8

    if (!key && !routingPreview && !connectionChanged) {
      return { kind: 'saved', channelId: currentChannel.id }
    }

    return {
      kind: 'preview',
      request: {
        type,
        key: key || undefined,
        base_url: baseUrl,
        channel_id: savedRoutingPreview ? currentChannel.id : undefined,
        channel_routing: routingPreview ? routing : undefined,
        header_override: routingPreview
          ? formValues.header_override || ''
          : undefined,
        proxy: routingPreview ? formValues.proxy || '' : undefined,
      },
    }
  }

  const routingPreview = type === 8 && hasModelListRoute(routing)
  if (!formValues.key?.trim() && !routingPreview) {
    return { kind: 'blocked', reason: 'create-key-required' }
  }

  return {
    kind: 'fetch',
    request: {
      type,
      key: formValues.key,
      base_url: formValues.base_url || '',
      channel_routing: routingPreview ? routing : undefined,
      header_override: routingPreview
        ? formValues.header_override || ''
        : undefined,
      proxy: routingPreview ? formValues.proxy || '' : undefined,
    },
  }
}

export type ModelDiscoveryResult =
  | { kind: 'fetched'; models: string[] }
  | { kind: 'failed'; message?: string }

export type ModelDiscoveryFetchers = {
  fetchSavedModels: (channelId: number) => Promise<FetchModelsResponse>
  fetchPreviewModels: (
    request: FetchModelsPreviewParams
  ) => Promise<FetchModelsResponse>
}

/** Runs a discovery request; request errors propagate to the caller. */
export async function executeModelDiscovery(
  plan: ModelDiscoveryRequest,
  fetchers: ModelDiscoveryFetchers
): Promise<ModelDiscoveryResult> {
  const response =
    plan.kind === 'saved'
      ? await fetchers.fetchSavedModels(plan.channelId)
      : await fetchers.fetchPreviewModels(plan.request)
  if (!response.success) {
    return { kind: 'failed', message: response.message || undefined }
  }
  return {
    kind: 'fetched',
    models: Array.isArray(response.data) ? response.data : [],
  }
}

export type MissingModelsResolution = 'cancel' | 'submit' | 'add'

export function settlePendingConfirmation<T>(
  pending: { current: ((value: T) => void) | null },
  value: T
): void {
  const resolve = pending.current
  pending.current = null
  resolve?.(value)
}

export function cancelPendingChannelMutationConfirmations(
  missingModels: {
    current: ((value: MissingModelsResolution) => void) | null
  },
  statusCodeRisk: { current: ((value: boolean) => void) | null }
): void {
  settlePendingConfirmation(missingModels, 'cancel')
  settlePendingConfirmation(statusCodeRisk, false)
}

export type ChannelMutationTarget =
  | { kind: 'create' }
  | { kind: 'update'; channelId: number; isMultiKey: boolean }

export type ChannelMutationUpdatePayload = Partial<Channel> & {
  multi_key_mode?: 'random' | 'polling'
  key_mode?: 'append' | 'replace'
}

type ChannelMutationResponse = {
  success: boolean
  message?: string
}

export type ChannelMutationDependencies = {
  confirmStatusCodeRisk: (detailItems: string[]) => Promise<boolean>
  confirmMissingModels: (
    missingModels: string[]
  ) => Promise<MissingModelsResolution>
  createChannel: (
    payload: ReturnType<typeof transformFormDataToCreatePayload>
  ) => Promise<ChannelMutationResponse>
  updateChannel: (
    channelId: number,
    payload: ChannelMutationUpdatePayload
  ) => Promise<ChannelMutationResponse>
  refreshChannels: () => void
  onModelsChanged?: (models: string) => void
  onRequestStateChange?: (pending: boolean) => void
}

export type ChannelMutationOutcome =
  | {
      status: 'field-error'
      field: 'key'
      message: string
    }
  | {
      status: 'validation-error'
      reason: 'invalid-status-code-mapping'
      field: 'status_code_mapping'
      entries: string[]
    }
  | {
      status: 'validation-error'
      reason: 'invalid-model-mapping'
      field: 'model_mapping'
      message: string
    }
  | {
      status: 'cancelled'
      reason: 'status-code-risk' | 'missing-model-mapping'
    }
  | {
      status: 'rejected'
      operation: 'create' | 'update'
      message?: string
    }
  | {
      status: 'request-error'
      operation: 'create' | 'update'
      error: unknown
    }
  | { status: 'created' }
  | { status: 'updated' }

export async function executeChannelMutation(
  input: {
    formValues: ChannelFormValues
    baseline: ChannelMutationBaseline
    target: ChannelMutationTarget
  },
  dependencies: ChannelMutationDependencies
): Promise<ChannelMutationOutcome> {
  const { baseline, target } = input
  const formValues = { ...input.formValues }

  if (target.kind === 'create' && !formValues.key?.trim()) {
    return {
      status: 'field-error',
      field: 'key',
      message: 'API key is required',
    }
  }

  if (formValues.status_code_mapping?.trim()) {
    const invalidEntries = collectInvalidStatusCodeEntries(
      formValues.status_code_mapping
    )
    if (invalidEntries.length > 0) {
      return {
        status: 'validation-error',
        reason: 'invalid-status-code-mapping',
        field: 'status_code_mapping',
        entries: invalidEntries,
      }
    }

    const riskyRedirects = collectNewDisallowedStatusCodeRedirects(
      baseline.statusCodeMapping,
      formValues.status_code_mapping
    )
    if (
      riskyRedirects.length > 0 &&
      !(await dependencies.confirmStatusCodeRisk(riskyRedirects))
    ) {
      return { status: 'cancelled', reason: 'status-code-risk' }
    }
  }

  const modelMapping = formValues.model_mapping?.trim() || ''
  if (modelMapping) {
    const validation = validateModelMappingJson(modelMapping)
    if (!validation.valid) {
      return {
        status: 'validation-error',
        reason: 'invalid-model-mapping',
        field: 'model_mapping',
        message: validation.error || 'Invalid model mapping',
      }
    }

    const normalizedModels = parseModelsString(formValues.models || '')
    const missingModels = findMissingModelsInMapping(
      modelMapping,
      normalizedModels
    )
    const shouldPromptMissing =
      missingModels.length > 0 &&
      hasModelConfigChanged(
        normalizedModels,
        modelMapping,
        baseline.models,
        baseline.modelMapping
      )

    if (shouldPromptMissing) {
      const resolution = await dependencies.confirmMissingModels(missingModels)
      if (resolution === 'cancel') {
        return { status: 'cancelled', reason: 'missing-model-mapping' }
      }
      if (resolution === 'add') {
        formValues.models = formatModelsArray([
          ...normalizedModels,
          ...missingModels,
        ])
        dependencies.onModelsChanged?.(formValues.models)
      }
    }
  }

  const operation = target.kind === 'create' ? 'create' : 'update'
  dependencies.onRequestStateChange?.(true)
  try {
    const response =
      target.kind === 'create'
        ? await dependencies.createChannel(
            transformFormDataToCreatePayload(formValues)
          )
        : await dependencies.updateChannel(
            target.channelId,
            target.isMultiKey
              ? {
                  ...transformFormDataToUpdatePayload(
                    formValues,
                    target.channelId,
                    baseline.status
                  ),
                  key_mode: formValues.key_mode,
                  multi_key_mode: formValues.multi_key_type,
                }
              : transformFormDataToUpdatePayload(
                  formValues,
                  target.channelId,
                  baseline.status
                )
          )

    if (!response.success) {
      return { status: 'rejected', operation, message: response.message }
    }

    dependencies.refreshChannels()
    return target.kind === 'create'
      ? { status: 'created' }
      : { status: 'updated' }
  } catch (error: unknown) {
    return { status: 'request-error', operation, error }
  } finally {
    dependencies.onRequestStateChange?.(false)
  }
}
