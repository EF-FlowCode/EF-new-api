import { useMemo } from 'react'
import { useFormContext, useWatch } from 'react-hook-form'
import { FileText, KeyRound, RefreshCw, Settings } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import {
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import {
  FIELD_DESCRIPTIONS,
  FIELD_PLACEHOLDERS,
  isModelFetchableChannel,
} from '../../../constants'
import { HTTP_PROTOCOL_HTTP1, type ChannelFormValues } from '../../../lib'
import { SectionCard } from './section-card'

const UPSTREAM_DETECTED_MODEL_PREVIEW_LIMIT = 8

function parseSettingsRecord(
  settings: string | undefined
): Record<string, unknown> {
  if (!settings?.trim()) return {}
  try {
    const parsed = JSON.parse(settings)
    if (parsed && typeof parsed === 'object' && !Array.isArray(parsed)) {
      return parsed as Record<string, unknown>
    }
  } catch {
    return {}
  }
  return {}
}

function formatUnixTime(timestamp: unknown): string {
  const seconds = Number(timestamp)
  if (!Number.isFinite(seconds) || seconds <= 0) return '-'
  return new Date(seconds * 1000).toLocaleString()
}

export function ConnectionExtraSection() {
  const { t } = useTranslation()
  const form = useFormContext<ChannelFormValues>()
  const currentHttpProtocol = useWatch({
    control: form.control,
    name: 'http_protocol',
  })

  return (
    <SectionCard
      title={t('Channel Extra Settings')}
      icon={<Settings className='h-4 w-4' />}
    >
      <FormField
        control={form.control}
        name='proxy'
        render={({ field }) => (
          <FormItem>
            <FormLabel>{t('Proxy Address')}</FormLabel>
            <FormControl>
              <Input
                placeholder={t('socks5://user:pass@host:port')}
                {...field}
              />
            </FormControl>
            <FormDescription>
              {t(
                'Network proxy for this channel (supports HTTP, HTTPS, SOCKS5, and SOCKS5H)'
              )}
            </FormDescription>
            <FormMessage />
          </FormItem>
        )}
      />

      <div className='grid gap-4 sm:grid-cols-2'>
        <FormField
          control={form.control}
          name='http_protocol'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('HTTP Protocol')}</FormLabel>
              <Select
                value={field.value || 'auto'}
                onValueChange={(value) => {
                  field.onChange(value)
                  if (value === HTTP_PROTOCOL_HTTP1) {
                    form.setValue('http2_connection_shards', 1, {
                      shouldDirty: true,
                      shouldValidate: true,
                    })
                  }
                }}
              >
                <FormControl>
                  <SelectTrigger className='w-full'>
                    <SelectValue />
                  </SelectTrigger>
                </FormControl>
                <SelectContent>
                  <SelectGroup>
                    <SelectItem value='auto'>{t('Auto')}</SelectItem>
                    <SelectItem value='http1'>{t('HTTP/1.1')}</SelectItem>
                  </SelectGroup>
                </SelectContent>
              </Select>
              <FormDescription>
                {t(
                  'Auto negotiates HTTP/2 when available. HTTP/1.1 forces multiple keep-alive connections under concurrency.'
                )}
              </FormDescription>
              <FormMessage />
            </FormItem>
          )}
        />

        <FormField
          control={form.control}
          name='http2_connection_shards'
          render={({ field }) => {
            const http1Selected = currentHttpProtocol === HTTP_PROTOCOL_HTTP1
            return (
              <FormItem>
                <FormLabel>{t('HTTP/2 Connection Shards')}</FormLabel>
                <Select
                  value={String(field.value || 1)}
                  disabled={http1Selected}
                  onValueChange={(value) => field.onChange(Number(value))}
                >
                  <FormControl>
                    <SelectTrigger className='w-full'>
                      <SelectValue />
                    </SelectTrigger>
                  </FormControl>
                  <SelectContent>
                    <SelectGroup>
                      {Array.from({ length: 8 }, (_, index) => {
                        const value = String(index + 1)
                        return (
                          <SelectItem key={value} value={value}>
                            {value}
                          </SelectItem>
                        )
                      })}
                    </SelectGroup>
                  </SelectContent>
                </Select>
                <FormDescription>
                  {http1Selected
                    ? t(
                        'HTTP/2 connection shards are unavailable when HTTP/1.1 is selected.'
                      )
                    : t(
                        'Spread HTTP/2 traffic across multiple reusable connections to the same upstream origin (1-8).'
                      )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )
          }}
        />
      </div>
    </SectionCard>
  )
}

export function UpstreamModelDetectionSection() {
  const { t } = useTranslation()
  const form = useFormContext<ChannelFormValues>()
  const currentType = useWatch({ control: form.control, name: 'type' })
  const currentRouting = useWatch({
    control: form.control,
    name: 'channel_routing',
  })
  const currentSettings = useWatch({ control: form.control, name: 'settings' })

  const meta = useMemo(() => {
    const settings = parseSettingsRecord(currentSettings)
    const detectedModels = Array.isArray(
      settings.upstream_model_update_last_detected_models
    )
      ? settings.upstream_model_update_last_detected_models
          .map((model) => String(model || '').trim())
          .filter(Boolean)
      : []
    return {
      lastCheckTime: settings.upstream_model_update_last_check_time,
      detectedModels: Array.from(new Set(detectedModels)),
    }
  }, [currentSettings])

  if (!isModelFetchableChannel(currentType, currentRouting)) return null

  const preview = meta.detectedModels.slice(
    0,
    UPSTREAM_DETECTED_MODEL_PREVIEW_LIMIT
  )
  const omittedCount = meta.detectedModels.length - preview.length

  return (
    <SectionCard
      title={t('Upstream Model Detection Settings')}
      icon={<RefreshCw className='h-4 w-4' />}
    >
      <div className='divide-border space-y-0 divide-y border-y'>
        <FormField
          control={form.control}
          name='upstream_model_update_check_enabled'
          render={({ field }) => (
            <FormItem className='flex items-center justify-between px-4 py-3'>
              <div className='space-y-0.5'>
                <FormLabel>{t('Upstream Model Update Check')}</FormLabel>
                <FormDescription>
                  {t('Periodically check for upstream model changes')}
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
        <p className='text-muted-foreground px-4 py-2 text-sm'>
          {t(
            'New models require approval. Missing models keep their routes until removal is confirmed.'
          )}
        </p>
      </div>
      <FormField
        control={form.control}
        name='upstream_model_update_ignored_models'
        render={({ field }) => (
          <FormItem>
            <FormLabel>{t('Ignored upstream models')}</FormLabel>
            <FormControl>
              <Input
                placeholder={t(
                  'e.g., gpt-4.1-nano,regex:^claude-.*$,regex:^sora-.*$'
                )}
                {...field}
              />
            </FormControl>
            <FormDescription>
              {t(
                'Comma-separated exact model names. Prefix with regex: to ignore by regular expression.'
              )}
            </FormDescription>
            <FormMessage />
          </FormItem>
        )}
      />
      <div className='text-muted-foreground space-y-2 border-t pt-3 text-xs'>
        <div>
          <span className='text-foreground font-medium'>
            {t('Last check time')}:
          </span>{' '}
          {formatUnixTime(meta.lastCheckTime)}
        </div>
        <div>
          <span className='text-foreground font-medium'>
            {t('Last detected addable models')}:
          </span>{' '}
          {meta.detectedModels.length === 0 ? (
            t('None')
          ) : (
            <>
              <span className='break-all'>{preview.join(', ')}</span>
              {omittedCount > 0 && (
                <span className='ml-1'>
                  {t('({{total}} total, {{omit}} omitted)', {
                    total: meta.detectedModels.length,
                    omit: omittedCount,
                  })}
                </span>
              )}
            </>
          )}
        </div>
      </div>
    </SectionCard>
  )
}

export function PriceSyncSection() {
  const { t } = useTranslation()
  const form = useFormContext<ChannelFormValues>()
  return (
    <SectionCard
      title={t('Upstream price sync')}
      icon={<KeyRound className='h-4 w-4' />}
    >
      <div className='grid gap-3 sm:grid-cols-2'>
        <FormField
          control={form.control}
          name='ratio_sync_access_token'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('Access Token')}</FormLabel>
              <FormControl>
                <Input type='password' autoComplete='off' {...field} />
              </FormControl>
              <FormMessage />
            </FormItem>
          )}
        />
        <FormField
          control={form.control}
          name='ratio_sync_user_id'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('User ID')}</FormLabel>
              <FormControl>
                <Input
                  type='number'
                  min={1}
                  value={field.value || ''}
                  onChange={(event) =>
                    field.onChange(Number(event.target.value) || 0)
                  }
                />
              </FormControl>
              <FormDescription>
                {t(
                  'Optional for nap_ access tokens; required for legacy system access tokens.'
                )}
              </FormDescription>
              <FormMessage />
            </FormItem>
          )}
        />
      </div>
    </SectionCard>
  )
}

export function InternalNotesSection() {
  const { t } = useTranslation()
  const form = useFormContext<ChannelFormValues>()
  return (
    <SectionCard
      title={t('Internal Notes')}
      icon={<FileText className='h-4 w-4' />}
    >
      <div className='grid gap-4 sm:grid-cols-2'>
        <FormField
          control={form.control}
          name='tag'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('Tag')}</FormLabel>
              <FormControl>
                <Input placeholder={t(FIELD_PLACEHOLDERS.TAG)} {...field} />
              </FormControl>
              <FormDescription>{t(FIELD_DESCRIPTIONS.TAG)}</FormDescription>
              <FormMessage />
            </FormItem>
          )}
        />

        <FormField
          control={form.control}
          name='remark'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('Remark')}</FormLabel>
              <FormControl>
                <Textarea
                  placeholder={t(FIELD_PLACEHOLDERS.REMARK)}
                  rows={2}
                  {...field}
                />
              </FormControl>
              <FormDescription>{t(FIELD_DESCRIPTIONS.REMARK)}</FormDescription>
              <FormMessage />
            </FormItem>
          )}
        />
      </div>
    </SectionCard>
  )
}
