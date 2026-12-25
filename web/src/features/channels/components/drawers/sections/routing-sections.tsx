import { useFormContext, useWatch } from 'react-hook-form'
import {
  ArrowRight,
  HelpCircle,
  PanelLeftOpen,
  Route,
  ShieldCheck,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import {
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { FIELD_DESCRIPTIONS, FIELD_PLACEHOLDERS } from '../../../constants'
import type { ModelRedirectWorkbench } from '../../../hooks/use-model-redirect-workbench'
import type { ChannelFormValues, EndpointSupport } from '../../../lib'
import { ChannelRateLimitEditor } from '../../editors/channel-rate-limit-editor'
import { ErrorFilterRulesEditor } from '../../editors/error-filter-rules-editor'
import { RiskControlHeadersEditor } from '../../editors/risk-control-headers-editor'
import { ModelMappingEditor } from '../../model-mapping-editor'
import { EndpointSupportSummary } from '../endpoint-support-summary'
import {
  formatModelNames,
  type ModelMappingGuardrail,
} from './model-mapping-guardrail'
import { SectionCard } from './section-card'

const MODEL_MAPPING_PREVIEW_FALLBACK: Array<{
  source: string
  target: string
}> = [{ source: 'client-model', target: 'upstream-model' }]

export function EndpointSupportSection({
  support,
  onEditRoutes,
}: {
  support: EndpointSupport
  onEditRoutes: () => void
}) {
  const { t } = useTranslation()
  const form = useFormContext<ChannelFormValues>()
  const currentType = useWatch({ control: form.control, name: 'type' })
  return (
    <SectionCard
      title={t('Supported request endpoints')}
      icon={<Route className='h-4 w-4' />}
    >
      <EndpointSupportSummary
        support={support}
        currentType={currentType}
        onEditRoutes={onEditRoutes}
      />
    </SectionCard>
  )
}

export function ModelMappingSection({
  guardrail,
  disabled,
  sourceModelOptions,
  targetModelOptions,
  onAddMissingModels,
  onViewModels,
  onBatchAdd,
  workbench,
}: {
  guardrail: ModelMappingGuardrail
  disabled: boolean
  /** Request names offered in the left column: the channel's models. */
  sourceModelOptions: string[]
  /** Upstream names offered in the right column. */
  targetModelOptions: string[]
  onAddMissingModels: (models: string[]) => void
  onViewModels: () => void
  /** Opens the batch mapping dialog; hidden when not given. */
  onBatchAdd?: () => void
  /** Floating redirect panel and draft requests from elsewhere. */
  workbench: Pick<
    ModelRedirectWorkbench,
    | 'viewportWide'
    | 'panelOpen'
    | 'panelActive'
    | 'openPanel'
    | 'closePanel'
    | 'draftRequest'
    | 'clearDraftRequest'
  >
}) {
  const { t } = useTranslation()
  const form = useFormContext<ChannelFormValues>()
  const previewPairs =
    guardrail.entries.length > 0
      ? guardrail.entries.slice(0, 3)
      : MODEL_MAPPING_PREVIEW_FALLBACK
  const remainingCount =
    guardrail.entries.length > 3 ? guardrail.entries.length - 3 : 0

  return (
    <SectionCard>
      <FormField
        control={form.control}
        name='model_mapping'
        render={({ field }) => (
          <FormItem>
            <div className='flex items-center gap-2'>
              <FormLabel className='mb-0'>{t('Model Mapping')}</FormLabel>
              <Tooltip>
                <TooltipTrigger asChild>
                  <Button
                    type='button'
                    variant='ghost'
                    size='icon-sm'
                    className='text-muted-foreground hover:text-foreground size-auto p-0'
                    aria-label='How model mapping works'
                  >
                    <HelpCircle className='h-4 w-4' />
                  </Button>
                </TooltipTrigger>
                <TooltipContent
                  side='top'
                  align='start'
                  className='max-w-xs space-y-2 text-left'
                >
                  <p className='text-xs font-semibold tracking-wide uppercase'>
                    {t('Request flow')}
                  </p>
                  <div className='space-y-1 font-mono text-xs'>
                    {previewPairs.map((pair) => (
                      <div
                        key={`${pair.source}-${pair.target}`}
                        className='flex items-center gap-1'
                      >
                        <span>{pair.source}</span>
                        <ArrowRight className='h-3.5 w-3.5 opacity-70' />
                        <span>{pair.target}</span>
                      </div>
                    ))}
                    {remainingCount > 0 && (
                      <div className='text-[11px] opacity-70'>
                        +{remainingCount} {t('more mapping')}
                        {remainingCount > 1 ? 's' : ''}
                      </div>
                    )}
                  </div>
                  <p className='text-[11px] leading-relaxed opacity-80'>
                    {t(
                      'Users call the model on the left. The platform forwards the request to the upstream model on the right.'
                    )}
                  </p>
                </TooltipContent>
              </Tooltip>
              {workbench.viewportWide && (
                <Button
                  type='button'
                  variant='outline'
                  size='sm'
                  className='ml-auto'
                  onClick={
                    workbench.panelOpen
                      ? workbench.closePanel
                      : workbench.openPanel
                  }
                >
                  <PanelLeftOpen aria-hidden='true' />
                  {workbench.panelOpen
                    ? t('Hide redirect panel')
                    : t('Redirect panel')}
                </Button>
              )}
            </div>
            {workbench.panelActive ? (
              <Alert>
                <AlertDescription className='flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between'>
                  <span>
                    {t(
                      'Model mappings are being edited in the floating panel.'
                    )}
                  </span>
                  <Button
                    type='button'
                    variant='outline'
                    size='sm'
                    onClick={workbench.closePanel}
                  >
                    {t('Close the panel to edit here')}
                  </Button>
                </AlertDescription>
              </Alert>
            ) : (
              <FormControl>
                <ModelMappingEditor
                  value={field.value || ''}
                  onChange={field.onChange}
                  disabled={disabled}
                  sourceModelOptions={sourceModelOptions}
                  targetModelOptions={targetModelOptions}
                  onBatchAdd={onBatchAdd}
                  draftRequest={workbench.draftRequest}
                  onDraftRequestHandled={workbench.clearDraftRequest}
                />
              </FormControl>
            )}
            <FormDescription>
              {t(FIELD_DESCRIPTIONS.MODEL_MAPPING)}
            </FormDescription>
            {guardrail.invalidJson && (
              <Alert variant='destructive' className='mt-3'>
                <AlertDescription>
                  {t('Model Mapping must be a JSON object like')}{' '}
                  <code className='font-mono'>{'{"gpt-4":"Azure-GPT4"}'}</code>
                  {t('. Please fix the JSON before saving.')}
                </AlertDescription>
              </Alert>
            )}
            {guardrail.missingSourceModels.length > 0 && (
              <Alert className='mt-3 border-amber-200 bg-amber-50 text-amber-900 dark:border-amber-500/40 dark:bg-amber-500/10 dark:text-amber-50'>
                <AlertDescription className='flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between'>
                  <span>
                    {t('Add')} {formatModelNames(guardrail.missingSourceModels)}{' '}
                    {t(
                      'to the Models list so users can use them before the mapping sends traffic upstream.'
                    )}
                  </span>
                  <span className='flex shrink-0 flex-wrap gap-2'>
                    <Button
                      type='button'
                      variant='outline'
                      size='sm'
                      disabled={disabled}
                      onClick={() =>
                        onAddMissingModels(guardrail.missingSourceModels)
                      }
                    >
                      {t('Add missing models')}
                    </Button>
                    <Button
                      type='button'
                      variant='ghost'
                      size='sm'
                      onClick={onViewModels}
                    >
                      {t('View models')}
                    </Button>
                  </span>
                </AlertDescription>
              </Alert>
            )}
            <FormMessage />
          </FormItem>
        )}
      />
    </SectionCard>
  )
}

export function RoutingStrategySection() {
  const { t } = useTranslation()
  const form = useFormContext<ChannelFormValues>()
  return (
    <SectionCard
      title={t('Routing Strategy')}
      icon={<Route className='h-4 w-4' />}
    >
      <div className='grid gap-4 sm:grid-cols-2'>
        <FormField
          control={form.control}
          name='priority'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('Priority')}</FormLabel>
              <FormControl>
                <Input
                  type='number'
                  placeholder='0'
                  {...field}
                  onChange={(e) => field.onChange(Number(e.target.value))}
                />
              </FormControl>
              <FormDescription>
                {t(FIELD_DESCRIPTIONS.PRIORITY)}
              </FormDescription>
              <FormMessage />
            </FormItem>
          )}
        />

        <FormField
          control={form.control}
          name='weight'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('Weight')}</FormLabel>
              <FormControl>
                <Input
                  type='number'
                  placeholder='0'
                  {...field}
                  onChange={(e) => field.onChange(Number(e.target.value))}
                />
              </FormControl>
              <FormDescription>{t(FIELD_DESCRIPTIONS.WEIGHT)}</FormDescription>
              <FormMessage />
            </FormItem>
          )}
        />
      </div>

      <FormField
        control={form.control}
        name='test_model'
        render={({ field }) => (
          <FormItem>
            <FormLabel>{t('Test Model')}</FormLabel>
            <FormControl>
              <Input
                placeholder={t(FIELD_PLACEHOLDERS.TEST_MODEL)}
                {...field}
              />
            </FormControl>
            <FormDescription>
              {t(FIELD_DESCRIPTIONS.TEST_MODEL)}
            </FormDescription>
            <FormMessage />
          </FormItem>
        )}
      />

      <FormField
        control={form.control}
        name='auto_ban'
        render={({ field }) => (
          <FormItem className='flex items-center justify-between'>
            <div className='space-y-0.5'>
              <FormLabel>{t('Auto Ban')}</FormLabel>
              <FormDescription>
                {t(FIELD_DESCRIPTIONS.AUTO_BAN)}
              </FormDescription>
            </div>
            <FormControl>
              <Switch
                checked={field.value === 1}
                onCheckedChange={(checked) => field.onChange(checked ? 1 : 0)}
              />
            </FormControl>
          </FormItem>
        )}
      />
    </SectionCard>
  )
}

export function RoutingResilienceSection({
  channelId,
}: {
  channelId: number | null
}) {
  const { t } = useTranslation()
  const form = useFormContext<ChannelFormValues>()
  return (
    <SectionCard
      title={t('Routing Resilience')}
      icon={<ShieldCheck className='h-4 w-4' />}
      className='space-y-6'
    >
      <FormField
        control={form.control}
        name='rate_limit'
        render={({ field }) => (
          <FormItem>
            <FormControl>
              <ChannelRateLimitEditor
                value={field.value}
                onChange={field.onChange}
              />
            </FormControl>
          </FormItem>
        )}
      />

      <div className='border-t pt-5'>
        <FormField
          control={form.control}
          name='risk_control_headers'
          render={({ field }) => (
            <FormItem>
              <FormControl>
                <RiskControlHeadersEditor
                  value={field.value}
                  onChange={field.onChange}
                />
              </FormControl>
            </FormItem>
          )}
        />
      </div>

      <div className='border-t pt-5'>
        <FormField
          control={form.control}
          name='error_filter_rules'
          render={({ field }) => (
            <FormItem>
              <FormControl>
                <ErrorFilterRulesEditor
                  value={field.value}
                  onChange={field.onChange}
                  channelId={channelId ?? undefined}
                />
              </FormControl>
            </FormItem>
          )}
        />
      </div>
    </SectionCard>
  )
}
