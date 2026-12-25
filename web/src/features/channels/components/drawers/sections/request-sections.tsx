import { useFormContext, useWatch } from 'react-hook-form'
import { Code, SlidersHorizontal, Wand2, Workflow } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Button } from '@/components/ui/button'
import {
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import { JsonEditor } from '@/components/json-editor'
import {
  CHANNEL_TYPE_OLLAMA,
  CLAUDE_FIELD_PASSTHROUGH_TYPES,
  FIELD_PASSTHROUGH_TYPES,
  OPENAI_FIELD_PASSTHROUGH_TYPES,
} from '../../../constants'
import type { ChannelFormValues } from '../../../lib'
import type { PassthroughKind } from '../../dialogs/passthrough-warning-dialog'
import { SectionCard, SubHeading } from './section-card'

const PARAM_OVERRIDE_TEMPLATE = {
  operations: [
    {
      path: 'temperature',
      mode: 'set',
      value: 0.7,
      conditions: [{ path: 'model', mode: 'prefix', value: 'gpt' }],
      logic: 'AND',
    },
  ],
}

const HEADER_OVERRIDE_TEMPLATE = {
  '*': true,
  're:^X-Trace-.*$': true,
  'X-Foo': '{client_header:X-Foo}',
  Authorization: 'Bearer {api_key}',
}

export function OverrideRulesSection({
  disabled,
  onOpenParamOverrideEditor,
  confirmEnablePassthrough,
}: {
  disabled: boolean
  onOpenParamOverrideEditor: () => void
  confirmEnablePassthrough: (kind: PassthroughKind) => Promise<boolean>
}) {
  const { t } = useTranslation()
  const form = useFormContext<ChannelFormValues>()
  return (
    <SectionCard
      title={t('Override Rules')}
      icon={<Code className='h-4 w-4' />}
    >
      <FormField
        control={form.control}
        name='status_code_mapping'
        render={({ field }) => (
          <FormItem className='space-y-3'>
            <div className='space-y-1'>
              <FormLabel>{t('Status Code Mapping')}</FormLabel>
              <FormDescription>
                {t('Map upstream status codes to different codes')}
              </FormDescription>
            </div>
            <FormControl>
              <JsonEditor
                value={field.value || ''}
                onChange={field.onChange}
                disabled={disabled}
                keyPlaceholder='400'
                valuePlaceholder='500'
                keyLabel='Original Code'
                valueLabel='Mapped Code'
                emptyMessage={t('No status code mappings configured.')}
                template={{ '400': '500', '429': '503' }}
                valueType='string'
              />
            </FormControl>
            <FormMessage />
          </FormItem>
        )}
      />

      <FormField
        control={form.control}
        name='param_override'
        render={({ field }) => (
          <FormItem className='space-y-3 border-t pt-4'>
            <div className='flex flex-col gap-2 sm:flex-row sm:items-start sm:justify-between'>
              <div className='space-y-1'>
                <FormLabel>{t('Parameter Override')}</FormLabel>
                <FormDescription>
                  {t(
                    'Override request parameters. Cannot override stream parameter.'
                  )}
                </FormDescription>
              </div>
              <div className='flex flex-wrap gap-2'>
                <Button
                  type='button'
                  variant='outline'
                  size='sm'
                  onClick={onOpenParamOverrideEditor}
                >
                  <Wand2 className='mr-2 h-4 w-4' />
                  {t('Visual edit')}
                </Button>
                <Button
                  type='button'
                  variant='outline'
                  size='sm'
                  onClick={() =>
                    field.onChange(
                      JSON.stringify(PARAM_OVERRIDE_TEMPLATE, null, 2)
                    )
                  }
                >
                  <Code className='mr-2 h-4 w-4' />
                  {t('New Format Template')}
                </Button>
                <Button
                  type='button'
                  variant='ghost'
                  size='sm'
                  onClick={() => field.onChange('')}
                >
                  {t('Clear')}
                </Button>
              </div>
            </div>
            <FormControl>
              <JsonEditor
                value={field.value || ''}
                onChange={field.onChange}
                disabled={disabled}
                keyPlaceholder='temperature'
                valuePlaceholder='0.7'
                keyLabel='Parameter'
                valueLabel='Value'
                emptyMessage={t('No parameter overrides configured.')}
                template={{ temperature: 0.7, max_tokens: 2000, top_p: 1 }}
                valueType='any'
              />
            </FormControl>
            <FormMessage />
          </FormItem>
        )}
      />

      <FormField
        control={form.control}
        name='header_override'
        render={({ field }) => (
          <FormItem className='space-y-3 border-t pt-4'>
            <div className='flex flex-col gap-2 sm:flex-row sm:items-start sm:justify-between'>
              <div className='space-y-1'>
                <FormLabel>{t('Request Header Override')}</FormLabel>
                <FormDescription>
                  {t('Override request headers')}
                </FormDescription>
              </div>
              <div className='flex flex-wrap gap-2'>
                <Button
                  type='button'
                  variant='outline'
                  size='sm'
                  onClick={() =>
                    field.onChange(
                      JSON.stringify(HEADER_OVERRIDE_TEMPLATE, null, 2)
                    )
                  }
                >
                  {t('Fill Template')}
                </Button>
                <Button
                  type='button'
                  variant='outline'
                  size='sm'
                  onClick={() => {
                    // Same confirmation as the header passthrough quick option.
                    void confirmEnablePassthrough('headers').then(
                      (confirmed) => {
                        if (!confirmed) return
                        field.onChange(JSON.stringify({ '*': true }, null, 2))
                      }
                    )
                  }}
                >
                  {t('Passthrough Template')}
                </Button>
                <Button
                  type='button'
                  variant='outline'
                  size='sm'
                  onClick={() => {
                    try {
                      const parsed = JSON.parse(field.value || '{}')
                      field.onChange(JSON.stringify(parsed, null, 2))
                    } catch (_e) {
                      /* ignore invalid JSON */
                    }
                  }}
                >
                  {t('Format')}
                </Button>
                <Button
                  type='button'
                  variant='ghost'
                  size='sm'
                  onClick={() => field.onChange('')}
                >
                  {t('Clear')}
                </Button>
              </div>
            </div>
            <FormControl>
              <Textarea
                className='font-mono text-sm'
                rows={6}
                value={field.value || ''}
                onChange={field.onChange}
                disabled={disabled}
                placeholder={t('Enter JSON to override request headers')}
              />
            </FormControl>
            <FormDescription className='text-xs'>
              {t('Supported variables')}:{' '}
              <code className='bg-muted rounded px-1 py-0.5'>
                {'{api_key}'}
              </code>{' '}
              — {t('Channel key')},{' '}
              <code className='bg-muted rounded px-1 py-0.5'>
                {'{client_header:NAME}'}
              </code>{' '}
              — {t('Client header value')}
            </FormDescription>
            <FormMessage />
          </FormItem>
        )}
      />
    </SectionCard>
  )
}

export function RequestProcessingSection({
  confirmEnablePassthrough,
}: {
  confirmEnablePassthrough: (kind: PassthroughKind) => Promise<boolean>
}) {
  const { t } = useTranslation()
  const form = useFormContext<ChannelFormValues>()
  const currentType = useWatch({ control: form.control, name: 'type' })

  return (
    <SectionCard
      title={t('Request Processing')}
      icon={<Workflow className='h-4 w-4' />}
    >
      <div className='divide-border space-y-0 divide-y border-y'>
        {currentType === 1 && (
          <FormField
            control={form.control}
            name='force_format'
            render={({ field }) => (
              <FormItem className='flex items-center justify-between px-4 py-3'>
                <div className='space-y-0.5'>
                  <FormLabel>{t('Force Format')}</FormLabel>
                  <FormDescription>
                    {t(
                      'Force format response to OpenAI standard (OpenAI channel only)'
                    )}
                  </FormDescription>
                </div>
                <FormControl>
                  <Switch
                    checked={field.value}
                    onCheckedChange={field.onChange}
                  />
                </FormControl>
              </FormItem>
            )}
          />
        )}

        {currentType === CHANNEL_TYPE_OLLAMA && (
          <FormField
            control={form.control}
            name='ollama_openai_chat'
            render={({ field }) => (
              <FormItem className='flex items-center justify-between px-4 py-3'>
                <div className='space-y-0.5'>
                  <FormLabel>
                    {t('Use OpenAI-compatible Ollama chat API')}
                  </FormLabel>
                  <FormDescription>
                    {t(
                      'Send chat completions to the OpenAI-compatible /v1/chat/completions instead of the native Ollama /api/chat'
                    )}
                  </FormDescription>
                </div>
                <FormControl>
                  <Switch
                    checked={field.value === true}
                    onCheckedChange={field.onChange}
                  />
                </FormControl>
              </FormItem>
            )}
          />
        )}

        <FormField
          control={form.control}
          name='thinking_to_content'
          render={({ field }) => (
            <FormItem className='flex items-center justify-between px-4 py-3'>
              <div className='space-y-0.5'>
                <FormLabel>{t('Thinking to Content')}</FormLabel>
                <FormDescription>
                  {t('Convert reasoning_content to <think> tag in content')}
                </FormDescription>
              </div>
              <FormControl>
                <Switch
                  checked={field.value}
                  onCheckedChange={field.onChange}
                />
              </FormControl>
            </FormItem>
          )}
        />

        <FormField
          control={form.control}
          name='pass_through_body_enabled'
          render={({ field }) => (
            <FormItem className='flex items-center justify-between px-4 py-3'>
              <div className='space-y-0.5'>
                <FormLabel>{t('Pass Through Body')}</FormLabel>
                <FormDescription>
                  {t('Pass request body directly to upstream')}
                </FormDescription>
              </div>
              <FormControl>
                <Switch
                  checked={field.value}
                  onCheckedChange={(checked) => {
                    // Turning passthrough on needs an explicit acknowledgement
                    // (the drawer's dialog, shared with the quick options).
                    if (!checked) {
                      field.onChange(false)
                      return
                    }
                    void confirmEnablePassthrough('body').then((confirmed) => {
                      if (confirmed) field.onChange(true)
                    })
                  }}
                />
              </FormControl>
            </FormItem>
          )}
        />
        {(
          [
            {
              name: 'no_charge_empty_failure',
              label: t('Waive charges for empty streams'),
              description: t(
                'Do not charge for failed streams with no output.'
              ),
            },
            {
              name: 'strict_stream_terminal',
              label: t('Require stream end event'),
              description: t(
                'Report a stream error if the expected end event is missing.'
              ),
            },
          ] as const
        ).map((option) => (
          <FormField
            key={option.name}
            control={form.control}
            name={option.name}
            render={({ field }) => (
              <FormItem className='flex items-center justify-between px-4 py-3'>
                <div className='space-y-0.5'>
                  <FormLabel>{option.label}</FormLabel>
                  <FormDescription>{option.description}</FormDescription>
                </div>
                <FormControl>
                  <Switch
                    checked={field.value === true}
                    onCheckedChange={field.onChange}
                  />
                </FormControl>
              </FormItem>
            )}
          />
        ))}
      </div>

      <FormField
        control={form.control}
        name='system_prompt'
        render={({ field }) => (
          <FormItem>
            <FormLabel>{t('System Prompt')}</FormLabel>
            <FormControl>
              <Textarea
                placeholder={t(
                  'Enter system prompt (user prompt takes priority)'
                )}
                rows={3}
                {...field}
              />
            </FormControl>
            <FormDescription>
              {t('Default system prompt for this channel')}
            </FormDescription>
            <FormMessage />
          </FormItem>
        )}
      />

      <FormField
        control={form.control}
        name='system_prompt_override'
        render={({ field }) => (
          <FormItem className='flex items-center justify-between'>
            <div className='space-y-0.5'>
              <FormLabel>{t('System Prompt Concatenation')}</FormLabel>
              <FormDescription>
                {t('Concatenate channel system prompt with user&apos;s prompt')}
              </FormDescription>
            </div>
            <FormControl>
              <Switch checked={field.value} onCheckedChange={field.onChange} />
            </FormControl>
          </FormItem>
        )}
      />
    </SectionCard>
  )
}

function PassthroughSwitch({
  name,
  label,
  description,
}: {
  name: keyof ChannelFormValues
  label: string
  description: string
}) {
  const form = useFormContext<ChannelFormValues>()
  return (
    <FormField
      control={form.control}
      name={name}
      render={({ field }) => (
        <FormItem className='flex items-center justify-between gap-3 px-4 py-3'>
          <div className='space-y-0.5'>
            <FormLabel className='text-sm'>{label}</FormLabel>
            <FormDescription>{description}</FormDescription>
          </div>
          <FormControl>
            <Switch
              checked={field.value as boolean | undefined}
              onCheckedChange={field.onChange}
            />
          </FormControl>
        </FormItem>
      )}
    />
  )
}

export function FieldPassthroughSection() {
  const { t } = useTranslation()
  const form = useFormContext<ChannelFormValues>()
  const currentType = useWatch({ control: form.control, name: 'type' })
  if (!FIELD_PASSTHROUGH_TYPES.has(currentType)) return null

  return (
    <SectionCard>
      <SubHeading
        title={t('Field passthrough controls')}
        icon={<SlidersHorizontal className='h-3.5 w-3.5' />}
      />
      <div className='divide-border space-y-0 divide-y border-y'>
        <PassthroughSwitch
          name='allow_service_tier'
          label={t('Allow service_tier passthrough')}
          description={t('Pass through the service_tier field')}
        />

        {OPENAI_FIELD_PASSTHROUGH_TYPES.has(currentType) && (
          <>
            <PassthroughSwitch
              name='disable_store'
              label={t('Disable store passthrough')}
              description={t('When enabled, the store field will be blocked')}
            />
            <PassthroughSwitch
              name='allow_safety_identifier'
              label={t('Allow safety_identifier passthrough')}
              description={t('Pass through the safety_identifier field')}
            />
            <PassthroughSwitch
              name='allow_include_obfuscation'
              label={t('Allow include usage obfuscation passthrough')}
              description={t(
                'Pass through the include field for usage obfuscation'
              )}
            />
            <PassthroughSwitch
              name='allow_inference_geo'
              label={t('Allow inference geography passthrough')}
              description={t(
                'Pass through the inference_geo field for geographic routing'
              )}
            />
          </>
        )}

        {CLAUDE_FIELD_PASSTHROUGH_TYPES.has(currentType) && (
          <>
            <PassthroughSwitch
              name='allow_inference_geo'
              label={t('Allow inference_geo passthrough')}
              description={t(
                'Pass through the inference_geo field for Claude data residency region control'
              )}
            />
            <PassthroughSwitch
              name='allow_speed'
              label={t('Allow speed passthrough')}
              description={t(
                'Pass through the speed field for Claude inference speed mode control'
              )}
            />
            <PassthroughSwitch
              name='claude_beta_query'
              label={t('Allow Claude beta query passthrough')}
              description={t(
                'Pass through the anthropic-beta header for beta features'
              )}
            />
          </>
        )}
      </div>
    </SectionCard>
  )
}
