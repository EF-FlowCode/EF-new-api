import { useEffect, useMemo, useState } from 'react'
import { useFormContext, useWatch } from 'react-hook-form'
import {
  ArrowRightLeft,
  Boxes,
  Copy,
  Eraser,
  FileText,
  Loader2,
  PanelLeftOpen,
  Plus,
  Settings,
  Sparkles,
  X,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import {
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Skeleton } from '@/components/ui/skeleton'
import { MultiSelect } from '@/components/multi-select'
import { FIELD_DESCRIPTIONS, FIELD_PLACEHOLDERS } from '../../../constants'
import {
  modelDiscoveryPlanKey,
  useChannelModelDiscovery,
} from '../../../hooks/use-channel-model-discovery'
import {
  extractMappingSourceModels,
  extractRedirectModels,
  type ChannelFormValues,
} from '../../../lib'
import {
  planModelDiscovery,
  type ModelDiscoveryBlockReason,
} from '../../../lib/channel-mutation-workflow'
import type { Channel } from '../../../types'
import { ConfigureModelsDialog } from '../../dialogs/configure-models-dialog'
import { UpstreamModelSelection } from '../../upstream-model-selection'
import { formatModelNames } from './model-mapping-guardrail'
import { SectionCard } from './section-card'

type Option = { value: string; label: string; hint?: string }
type PrefillGroup = { id: number; name: string; items: string | string[] }

type ModelsSectionProps = {
  modelOptions: Option[]
  selectedModels: string[]
  onModelsChange: (models: string[]) => void
  hasRelatedModels: boolean
  hasAnyModels: boolean
  canFetchModels: boolean
  prefillGroups: PrefillGroup[]
  exposedTargetModels: string[]
  groupOptions: Option[]
  isLoadingGroups: boolean
  /** The saved channel when editing; decides how models are discovered. */
  currentChannel: Channel | null
  /** Models the channel was opened with (new / existing / removed split). */
  baselineModels: string[]
  isBatchMode: boolean
  /** Per-model "redirect" action in the discovery list (redirect workbench). */
  onRedirectModel?: (model: string) => void
  /** Per-model "redirect" action in the configure-models dialog. */
  onRedirectConfiguredModel?: (model: string) => void
  /** Upstream name → request name mapped to it (alias badge of a fetched model). */
  aliases?: Record<string, string>
  /** Receives the fetched upstream models (empty unless a fetch succeeded). */
  onUpstreamModelsChange?: (models: string[]) => void
  /** Floating redirect panel toggle; hidden when not given (narrow screens). */
  redirectPanel?: { open: boolean; onToggle: () => void }
  /** Opens the batch mapping dialog; hidden when not given. */
  onBatchRedirect?: () => void
  /** Shows the model mapping editor; enables the "edit mapping" link. */
  onEditMapping?: () => void
  onFillRelatedModels: () => void
  onFillAllModels: () => void
  onClearModels: () => void
  onCopyModels: () => void
  onAddPrefillGroup: (group: PrefillGroup) => void
}

// Long model lists collapse to "+N more"; every model stays selected.
const MAX_VISIBLE_MODEL_CHIPS = 8
const NO_MODELS: string[] = []

const BLOCK_MESSAGES: Record<ModelDiscoveryBlockReason, string> = {
  'unsupported-channel': 'This channel type does not support fetching models',
  'create-key-required': 'Please enter API key first',
  'changed-connection-key-required':
    'Enter a new API key to fetch models with unsaved connection settings',
}

export function ModelsSection(props: ModelsSectionProps) {
  const { t } = useTranslation()
  const form = useFormContext<ChannelFormValues>()
  const [configureOpen, setConfigureOpen] = useState(false)
  const [type, key, baseUrl, channelRouting, headerOverride, proxy, mapping] =
    useWatch({
      control: form.control,
      name: [
        'type',
        'key',
        'base_url',
        'channel_routing',
        'header_override',
        'proxy',
        'model_mapping',
      ],
    })

  // The request a fetch would send now; a result fetched with another plan
  // is stale.
  const livePlan = planModelDiscovery({
    formValues: {
      type,
      key,
      base_url: baseUrl,
      channel_routing: channelRouting,
      header_override: headerOverride,
      proxy,
    },
    currentChannel: props.currentChannel,
  })
  const discovery = useChannelModelDiscovery(modelDiscoveryPlanKey(livePlan))
  const isEditing = props.currentChannel !== null

  const mappingInfo = useMemo(
    () => ({
      redirectModels: extractRedirectModels(mapping || ''),
      redirectSourceModels: extractMappingSourceModels(mapping || ''),
    }),
    [mapping]
  )
  const redirectedCount = useMemo(() => {
    const sources = new Set(mappingInfo.redirectSourceModels)
    return props.selectedModels.filter((model) => sources.has(model)).length
  }, [mappingInfo.redirectSourceModels, props.selectedModels])

  // The drawer offers fetched upstream names to the redirect workbench.
  const upstreamModels =
    discovery.status === 'success' ? discovery.models : NO_MODELS
  const { onUpstreamModelsChange } = props
  useEffect(() => {
    onUpstreamModelsChange?.(upstreamModels)
  }, [onUpstreamModelsChange, upstreamModels])
  useEffect(
    () => () => onUpstreamModelsChange?.(NO_MODELS),
    [onUpstreamModelsChange]
  )

  const fetchModels = () => void discovery.fetch(livePlan)

  const redirectTools =
    props.redirectPanel || props.onBatchRedirect ? (
      <div className='flex flex-wrap gap-2'>
        {props.redirectPanel && (
          <Button
            type='button'
            variant='outline'
            size='sm'
            onClick={props.redirectPanel.onToggle}
          >
            <PanelLeftOpen aria-hidden='true' />
            {props.redirectPanel.open
              ? t('Hide redirect panel')
              : t('Redirect panel')}
          </Button>
        )}
        {props.onBatchRedirect && (
          <Button
            type='button'
            variant='outline'
            size='sm'
            onClick={props.onBatchRedirect}
          >
            <ArrowRightLeft aria-hidden='true' />
            {t('Batch redirect')}
          </Button>
        )}
      </div>
    ) : null

  const fetchAgainButton = (label: string) => (
    <Button
      type='button'
      variant='outline'
      size='sm'
      className='mt-2'
      onClick={fetchModels}
    >
      {t(label)}
    </Button>
  )

  const renderDiscovery = () => {
    switch (discovery.status) {
      case 'idle':
        return null
      case 'loading':
        return (
          <div className='text-muted-foreground flex items-center gap-2 text-sm'>
            <Loader2 className='size-4 animate-spin' aria-hidden='true' />
            {t('Fetching models...')}
          </div>
        )
      case 'blocked':
        return (
          <Alert>
            <AlertDescription>
              {t(BLOCK_MESSAGES[discovery.reason ?? 'unsupported-channel'])}
            </AlertDescription>
          </Alert>
        )
      case 'error':
        return (
          <Alert variant='destructive'>
            <AlertTitle>{t('Failed to fetch models')}</AlertTitle>
            <AlertDescription>
              {discovery.error && <p>{discovery.error}</p>}
              {fetchAgainButton('Retry')}
            </AlertDescription>
          </Alert>
        )
      case 'stale':
        return (
          <Alert>
            <AlertDescription>
              {t(
                'Connection settings changed. Fetch models again to refresh the list.'
              )}
              {fetchAgainButton('Fetch Models')}
            </AlertDescription>
          </Alert>
        )
      case 'success':
        if (discovery.models.length === 0) {
          return (
            <Alert>
              <AlertTitle>{t('No models returned by the upstream')}</AlertTitle>
              <AlertDescription>
                {t('You can add models manually or try fetching again.')}
                {fetchAgainButton('Retry')}
              </AlertDescription>
            </Alert>
          )
        }
        return (
          <div className='space-y-2'>
            {redirectTools}
            <UpstreamModelSelection
              models={discovery.models}
              selected={props.selectedModels}
              existingModels={
                isEditing ? props.baselineModels : props.selectedModels
              }
              onChange={props.onModelsChange}
              showChanges={isEditing}
              redirectModels={mappingInfo.redirectModels}
              redirectSourceModels={mappingInfo.redirectSourceModels}
              onRedirectModel={props.onRedirectModel}
              aliases={props.aliases}
            />
            {livePlan.kind === 'saved' && (
              <p className='text-muted-foreground text-xs'>
                {t(
                  'Model discovery uses the saved channel connection settings.'
                )}
              </p>
            )}
            {!isEditing && props.isBatchMode && (
              <p className='text-muted-foreground text-xs'>
                {t(
                  'Model discovery uses the first key; other keys are not tested.'
                )}
              </p>
            )}
          </div>
        )
    }
  }

  const discoveryContent = props.canFetchModels ? renderDiscovery() : null

  return (
    <SectionCard
      title={t('Models & Groups')}
      icon={<Boxes className='h-4 w-4' />}
    >
      <FormField
        control={form.control}
        name='models'
        render={() => (
          <FormItem>
            <div className='flex items-center justify-between gap-3'>
              <FormLabel>{t('Models *')}</FormLabel>
              <Button
                type='button'
                variant='outline'
                size='sm'
                onClick={() => setConfigureOpen(true)}
                disabled={props.selectedModels.length === 0}
              >
                <Settings className='mr-2 h-4 w-4' aria-hidden='true' />
                {t('Configure Models')}
              </Button>
            </div>
            <FormControl>
              <MultiSelect
                options={props.modelOptions}
                selected={props.selectedModels}
                onChange={props.onModelsChange}
                placeholder={t('Select models or add custom ones')}
                allowCreate
                createLabel='Add custom model "{{value}}"'
                maxVisibleChips={MAX_VISIBLE_MODEL_CHIPS}
                copyChipOnClick
              />
            </FormControl>
            <div className='text-muted-foreground text-sm'>
              <div className='flex flex-col gap-2'>
                <span>{t(FIELD_DESCRIPTIONS.MODELS)}</span>
                {redirectedCount > 0 && (
                  <span className='flex flex-wrap items-center gap-x-2'>
                    {t('{{count}} model(s) redirected', {
                      count: redirectedCount,
                    })}
                    {props.onEditMapping && (
                      <Button
                        type='button'
                        variant='link'
                        size='sm'
                        className='h-auto p-0'
                        onClick={props.onEditMapping}
                      >
                        {t('Edit mapping')}
                      </Button>
                    )}
                  </span>
                )}
                <div className='flex flex-wrap gap-2'>
                  <Button
                    type='button'
                    variant='outline'
                    size='sm'
                    onClick={props.onFillRelatedModels}
                    disabled={!props.hasRelatedModels}
                  >
                    <FileText className='mr-2 h-4 w-4' />
                    {t('Fill Related Models')}
                  </Button>
                  <Button
                    type='button'
                    variant='outline'
                    size='sm'
                    onClick={props.onFillAllModels}
                    disabled={!props.hasAnyModels}
                  >
                    <Plus className='mr-2 h-4 w-4' />
                    {t('Fill All Models')}
                  </Button>
                  {props.canFetchModels && (
                    <Button
                      type='button'
                      variant='outline'
                      size='sm'
                      onClick={fetchModels}
                      disabled={discovery.status === 'loading'}
                    >
                      {discovery.status === 'loading' ? (
                        <Loader2 className='mr-2 h-4 w-4 animate-spin' />
                      ) : (
                        <Sparkles className='mr-2 h-4 w-4' />
                      )}
                      {t('Fetch from Upstream')}
                    </Button>
                  )}
                  <Button
                    type='button'
                    variant='outline'
                    size='sm'
                    onClick={props.onClearModels}
                  >
                    <Eraser className='mr-2 h-4 w-4' />
                    {t('Clear All')}
                  </Button>
                  <Button
                    type='button'
                    variant='outline'
                    size='sm'
                    onClick={props.onCopyModels}
                  >
                    <Copy className='mr-2 h-4 w-4' />
                    {t('Copy All')}
                  </Button>
                  {props.prefillGroups.map((group) => (
                    <Button
                      key={group.id}
                      type='button'
                      variant='secondary'
                      size='sm'
                      onClick={() => props.onAddPrefillGroup(group)}
                    >
                      {group.name}
                    </Button>
                  ))}
                </div>
              </div>
            </div>
            {props.exposedTargetModels.length > 0 && (
              <Alert className='mt-3 border-amber-200 bg-amber-50 text-amber-900 dark:border-amber-500/40 dark:bg-amber-500/10 dark:text-amber-50'>
                <AlertDescription>
                  {t('The mapped upstream model(s)')}{' '}
                  {formatModelNames(props.exposedTargetModels)}{' '}
                  {t(
                    'are also listed here. Remove them from Models to keep the `/v1/models` response user-friendly and hide vendor-specific names.'
                  )}
                </AlertDescription>
              </Alert>
            )}
            <FormMessage />
          </FormItem>
        )}
      />

      {discoveryContent && (
        <div
          aria-live='polite'
          aria-label={t('Fetch from Upstream')}
          role='region'
          className='bg-muted/20 space-y-3 rounded-lg border p-3'
        >
          <div className='flex items-center justify-between gap-2'>
            <span className='text-sm font-medium'>
              {t('Fetch from Upstream')}
            </span>
            <Button
              type='button'
              variant='ghost'
              size='icon-sm'
              className='size-7'
              aria-label={t('Close')}
              title={t('Close')}
              onClick={discovery.reset}
            >
              <X className='size-4' aria-hidden='true' />
            </Button>
          </div>
          {discoveryContent}
        </div>
      )}

      <FormField
        control={form.control}
        name='group'
        render={({ field }) => (
          <FormItem>
            <FormLabel>{t('Groups *')}</FormLabel>
            <FormControl>
              {props.isLoadingGroups ? (
                <Skeleton className='h-10 w-full' />
              ) : (
                <MultiSelect
                  options={props.groupOptions}
                  selected={field.value}
                  onChange={field.onChange}
                  placeholder={t(FIELD_PLACEHOLDERS.GROUP)}
                />
              )}
            </FormControl>
            <FormDescription>{t(FIELD_DESCRIPTIONS.GROUP)}</FormDescription>
            <FormMessage />
          </FormItem>
        )}
      />

      {configureOpen && (
        <ConfigureModelsDialog
          open={configureOpen}
          models={props.selectedModels}
          onOpenChange={setConfigureOpen}
          onApply={props.onModelsChange}
          onRedirect={props.onRedirectConfiguredModel}
        />
      )}
    </SectionCard>
  )
}
