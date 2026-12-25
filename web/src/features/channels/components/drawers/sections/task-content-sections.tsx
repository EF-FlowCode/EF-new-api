import { useFormContext, useWatch } from 'react-hook-form'
import { useQuery } from '@tanstack/react-query'
import { Download, Puzzle } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { useAuthStore } from '@/stores/auth-store'
import { ROLE } from '@/lib/roles'
import {
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  useFormField,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import { StatusBadge } from '@/components/status-badge'
import { type ChannelFormValues } from '../../../lib'
import {
  bindingsForChannel,
  compareWithEmbeddedBuild,
  getTaskPluginProductionBindings,
  shortSourceHash,
  type TaskPluginBindingStatus,
} from '../../../lib/task-plugin-bindings'
import { SectionCard } from './section-card'

/**
 * Channel types a task plugin can run on, mirroring
 * model.TaskPluginKeyForChannel: OpenAI (sora), Ali (alibaba), Gemini
 * (google), MiniMax (hailuo), SunoAPI, Vertex AI, VolcEngine and Doubao Video
 * (doubao), Kling, Jimeng, Vidu, Sora and Ali Happyhorse (1001).
 */
const TASK_PLUGIN_CHANNEL_TYPES: ReadonlySet<number> = new Set([
  1, 17, 24, 35, 36, 41, 45, 50, 51, 52, 54, 55, 1001,
])

/** FormMessage with the schema message translated. */
function TranslatedFormMessage() {
  const { t } = useTranslation()
  const { error, formMessageId } = useFormField()
  if (!error?.message) return null
  return (
    <p
      data-slot='form-message'
      id={formMessageId}
      className='text-destructive text-sm'
    >
      {t(String(error.message))}
    </p>
  )
}

/**
 * eflow: where the server fetches finished task content (setting.content_host)
 * and how many connections it caches it with (setting.content_connections).
 * Shown for task plugin channel types, or whenever a value is already set.
 */
export function TaskContentDownloadSection() {
  const { t } = useTranslation()
  const form = useFormContext<ChannelFormValues>()
  const currentType = useWatch({ control: form.control, name: 'type' })
  const contentHost = useWatch({ control: form.control, name: 'content_host' })
  const contentConnections = useWatch({
    control: form.control,
    name: 'content_connections',
  })
  if (
    !TASK_PLUGIN_CHANNEL_TYPES.has(currentType) &&
    !contentHost?.trim() &&
    !contentConnections
  ) {
    return null
  }

  return (
    <SectionCard
      title={t('Task content download')}
      icon={<Download className='h-4 w-4' />}
    >
      <p className='text-muted-foreground text-xs'>
        {t(
          'Applies to tasks (such as videos) run by a task plugin on this channel: where and how the server fetches the finished content to cache and serve it.'
        )}
      </p>
      <div className='grid gap-4 sm:grid-cols-2'>
        <FormField
          control={form.control}
          name='content_host'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('Download host')}</FormLabel>
              <FormControl>
                <Input
                  placeholder='https://203.0.113.10:8443'
                  autoComplete='off'
                  {...field}
                  value={field.value ?? ''}
                />
              </FormControl>
              <FormDescription>
                {t(
                  'Replaces the scheme and host of the download URLs the plugin returns; the path and signature are kept. Format: http(s)://host[:port], without a path, query or credentials. Leave empty to download from the URL as returned.'
                )}
              </FormDescription>
              <TranslatedFormMessage />
            </FormItem>
          )}
        />
        <FormField
          control={form.control}
          name='content_connections'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('Download connections')}</FormLabel>
              <FormControl>
                {/* No min/max/step: native constraint validation would block
                    the submit silently while this tab is hidden; the form
                    schema checks the range instead. */}
                <Input
                  type='number'
                  inputMode='numeric'
                  name={field.name}
                  ref={field.ref}
                  onBlur={field.onBlur}
                  value={field.value ? String(field.value) : ''}
                  placeholder='0'
                  onChange={(event) => {
                    const raw = event.target.value
                    field.onChange(raw === '' ? 0 : Number(raw))
                  }}
                />
              </FormControl>
              <FormDescription>
                {t(
                  'Connections used to cache finished content (0–16). 0 uses the default of 8 ranged connections; 1 downloads the whole file over a single connection, which is faster for sources with a slow first byte.'
                )}
              </FormDescription>
              <TranslatedFormMessage />
            </FormItem>
          )}
        />
      </div>
    </SectionCard>
  )
}

const BINDING_STATES: Record<
  string,
  { label: string; variant: 'success' | 'neutral' | 'danger' | 'warning' }
> = {
  running: { label: 'Running', variant: 'success' },
  paused: { label: 'Paused', variant: 'neutral' },
  stale: { label: 'Cannot run', variant: 'danger' },
  not_applied: { label: 'Not applied on this node yet', variant: 'warning' },
}

const STALE_REASONS: Record<string, string> = {
  source_missing:
    'The bound source is neither stored nor embedded in this binary.',
  compile_failed: 'The bound source does not compile on this binary.',
  identity_mismatch: "The stored source does not match the binding's version.",
}

function BindingRow({ binding }: { binding: TaskPluginBindingStatus }) {
  const { t } = useTranslation()
  const state = BINDING_STATES[binding.state] ?? {
    label: binding.state,
    variant: 'neutral' as const,
  }
  const comparison = compareWithEmbeddedBuild(binding)
  return (
    <div className='space-y-2 rounded-lg border p-3 text-sm'>
      <div className='flex flex-wrap items-center gap-2'>
        <span className='font-medium'>{binding.key}</span>
        <span className='text-muted-foreground font-mono text-xs'>
          {binding.version}
        </span>
        <StatusBadge
          label={t(state.label)}
          variant={state.variant}
          size='sm'
          copyable={false}
        />
        {!binding.enabled && (
          <StatusBadge
            label={t('Binding disabled')}
            variant='neutral'
            size='sm'
            copyable={false}
          />
        )}
      </div>
      <dl className='grid gap-x-4 gap-y-1 text-xs sm:grid-cols-[auto_1fr]'>
        <dt className='text-muted-foreground'>{t('Bound source')}</dt>
        <dd className='font-mono break-all' title={binding.source_hash}>
          {shortSourceHash(binding.source_hash)}
          {!binding.source_stored && (
            <span className='text-warning ml-2 font-sans'>
              {t('Not in the source store')}
            </span>
          )}
        </dd>
        <dt className='text-muted-foreground'>{t('Embedded build')}</dt>
        <dd>
          {comparison === 'no-builtin' ? (
            t('This binary has no embedded build of this plugin')
          ) : (
            <>
              <span className='font-mono'>{binding.builtin_version}</span>{' '}
              <span
                className='text-muted-foreground font-mono'
                title={binding.builtin_source_hash}
              >
                {shortSourceHash(binding.builtin_source_hash)}
              </span>{' '}
              <span
                className={
                  comparison === 'differs'
                    ? 'text-warning'
                    : 'text-muted-foreground'
                }
              >
                {comparison === 'differs'
                  ? t('differs from the bound source')
                  : t('same as the bound source')}
              </span>
            </>
          )}
        </dd>
      </dl>
      {binding.state === 'stale' && binding.reason && (
        <p className='text-destructive text-xs'>
          {t(STALE_REASONS[binding.reason] ?? binding.reason)}
        </p>
      )}
    </div>
  )
}

/**
 * eflow: this channel's task plugin production binding, read-only. Only Root
 * can read the bindings; the card stays hidden for other admins, while the
 * list is unavailable, and when the channel has no binding.
 */
export function TaskPluginBindingSection({
  channelId,
}: {
  channelId: number | null
}) {
  const { t } = useTranslation()
  const isRoot = useAuthStore(
    (state) => (state.auth.user?.role ?? 0) >= ROLE.SUPER_ADMIN
  )
  const { data } = useQuery({
    queryKey: ['task-plugin', 'production-bindings'],
    queryFn: getTaskPluginProductionBindings,
    enabled: isRoot && Boolean(channelId),
    retry: false,
    staleTime: 30 * 1000,
  })
  const bindings = bindingsForChannel(data, channelId)
  if (bindings.length === 0) return null

  return (
    <SectionCard
      title={t('Task plugin binding')}
      icon={<Puzzle className='h-4 w-4' />}
    >
      <p className='text-muted-foreground text-xs'>
        {t(
          'Read-only. Which plugin source this channel runs in production; bindings are changed by the release process, not here.'
        )}
      </p>
      {bindings.map((binding) => (
        <BindingRow
          key={`${binding.key}:${binding.source_hash}`}
          binding={binding}
        />
      ))}
    </SectionCard>
  )
}
