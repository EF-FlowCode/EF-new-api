import { useMemo, useState } from 'react'
import { useFormContext, useFormState, useWatch } from 'react-hook-form'
import { useQueryClient } from '@tanstack/react-query'
import {
  ArrowDown,
  ArrowUp,
  Loader2,
  Plus,
  Radar,
  Route,
  Trash2,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { RadioGroup, RadioGroupItem } from '@/components/ui/radio-group'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { JsonCodeEditor } from '@/components/json-code-editor'
import { StatusBadge } from '@/components/status-badge'
import { probeChannelProtocols } from '../../../api'
import { REQUEST_ENDPOINT_TYPE_OPTIONS } from '../../../constants'
import {
  ADVANCED_CUSTOM_BALANCE_PATH,
  ADVANCED_CUSTOM_CONVERTER_OPTIONS,
  ADVANCED_CUSTOM_INCOMING_PATH_OPTIONS,
  ADVANCED_CUSTOM_MODEL_LIST_PATH,
  applyRoutingPreset,
  changeRouteMode,
  channelsQueryKeys,
  CHANNEL_TYPE_CUSTOM,
  defaultChannelRouting,
  effectiveDefault,
  getAdvancedCustomEndpointType,
  getChannelEndpointSupport,
  isAdvancedCustomConverterPathAllowed,
  matchingRoutingPreset,
  nonGovernedEndpoints,
  parseChannelOtherSettings,
  parseChannelRouting,
  recommendRoutingPreset,
  routeAllowsChatFallback,
  routesOnlyChannelType,
  ROUTING_PRESETS,
  setManagementRoute,
  splitManagementRoutes,
  stringifyChannelRouting,
  supportsProtocolRouting,
  supportsRoutingPresets,
  type AdvancedCustomConverter,
  type ChannelFormValues,
  type ChannelRoute,
  type ChannelRouteMode,
  type ChannelRouting,
  type RoutingPreset,
} from '../../../lib'
import type { UpstreamProtocolProbeResult } from '../../../types'
import { PassthroughWarningDialog } from '../../dialogs/passthrough-warning-dialog'
import { SectionCard } from './section-card'

const PRESET_LABELS: Record<RoutingPreset, string> = {
  all_native: 'All three entries native',
  chat_responses_native: 'Chat and Responses native, Messages to Chat',
  chat_native: 'Only Chat native, others to Chat',
  messages_only: 'Messages only',
}

const MODE_LABELS: Record<ChannelRouteMode, string> = {
  adapter: 'Channel adapter',
  proxy: 'Proxy route',
  reject: 'Not served',
}

const VERDICT_BADGE = {
  supported: { label: 'Supported', variant: 'success' },
  unsupported: { label: 'Unsupported', variant: 'danger' },
  unknown: { label: 'Inconclusive', variant: 'warning' },
} as const

const CUSTOM_INCOMING = '__custom__'

function endpointLabel(value: string): string {
  return (
    REQUEST_ENDPOINT_TYPE_OPTIONS.find((option) => option.value === value)
      ?.label ?? value
  )
}

function incomingPathLabel(path: string): string {
  const endpoint = getAdvancedCustomEndpointType(path)
  const label = REQUEST_ENDPOINT_TYPE_OPTIONS.find(
    (option) => option.value === endpoint
  )?.label
  if (!label) return path
  if (path.includes(':streamGenerateContent')) return `${label} (stream)`
  return label
}

/** The routing part of a table, without probe and confirmation metadata. */
function routesKey(routing: ChannelRouting | null): string {
  if (!routing) return ''
  return JSON.stringify({
    default: effectiveDefault(routing),
    routes: routing.routes ?? [],
  })
}

/**
 * eflow: the channel routing editor on the "Routing & Mapping" tab
 * (settings.channel_routing). Without a
 * stored table the channel follows its type defaults (no routes, the channel
 * adapter serves what it can) and nothing is written; the first edit stores
 * the whole table in the form, and saving the channel saves it. The retired
 * routing keys are not read. vLLM / SGLang use their fixed preset and are not
 * edited here.
 */
export function ChannelRoutingSection({
  channelId,
  savedType,
}: {
  /** The saved channel, for probing; null while creating. */
  channelId: number | null
  /** The channel type as stored; probing acts on the saved channel. */
  savedType: number | null
}) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const form = useFormContext<ChannelFormValues>()
  const [type, settingsText, routingText, passThrough] = useWatch({
    control: form.control,
    name: ['type', 'settings', 'channel_routing', 'pass_through_body_enabled'],
  })
  const [initialRouting] = useState(() =>
    parseChannelRouting(form.getValues('channel_routing') ?? '')
  )
  const settings = useMemo(
    () => parseChannelOtherSettings(settingsText),
    [settingsText]
  )
  const storedText = routingText?.trim() ?? ''
  const stored = useMemo(
    () => (storedText ? parseChannelRouting(storedText) : null),
    [storedText]
  )
  const defaults = useMemo(() => defaultChannelRouting(type), [type])
  const routing = stored ?? defaults
  const hasTable = storedText !== ''
  const invalidTable = hasTable && stored === null
  const edited = hasTable && routesKey(stored) !== routesKey(initialRouting)
  const routes = useMemo(() => routing.routes ?? [], [routing])
  const routesOnly = routesOnlyChannelType(type)
  const isCustom = type === CHANNEL_TYPE_CUSTOM

  const [mode, setMode] = useState<'visual' | 'json'>(
    invalidTable ? 'json' : 'visual'
  )
  const [jsonText, setJsonText] = useState(() =>
    invalidTable ? storedText : JSON.stringify(routing, null, 2)
  )

  const [probe, setProbe] = useState<UpstreamProtocolProbeResult | undefined>()
  const [probeModel, setProbeModel] = useState('')
  const [probing, setProbing] = useState(false)
  const latestProbe =
    probe ?? routing.probe ?? settings.upstream_protocol_probe ?? undefined
  const recommended = recommendRoutingPreset(latestProbe)
  const currentPreset = supportsRoutingPresets(type)
    ? matchingRoutingPreset(routing, type)
    : null
  const canProbe =
    channelId !== null &&
    savedType !== null &&
    savedType === type &&
    supportsProtocolRouting(type)

  const write = (next: ChannelRouting) => {
    form.setValue('channel_routing', stringifyChannelRouting(next), {
      shouldDirty: true,
      shouldValidate: true,
    })
  }

  const writeRoutes = (nextRoutes: ChannelRoute[]) =>
    write({ ...routing, routes: nextRoutes })

  // Custom channels edit the model list and balance routes separately.
  const split = isCustom
    ? splitManagementRoutes(routes)
    : { relay: routes, modelListPath: '', balancePath: '' }
  const managementRoutes = isCustom
    ? routes.filter((route) => !split.relay.includes(route))
    : []
  const writeRelayRoutes = (relay: ChannelRoute[]) =>
    writeRoutes([...relay, ...managementRoutes])

  const updateRoute = (index: number, route: ChannelRoute) =>
    writeRelayRoutes(split.relay.map((item, i) => (i === index ? route : item)))
  const moveRoute = (index: number, delta: number) => {
    const target = index + delta
    if (target < 0 || target >= split.relay.length) return
    const next = [...split.relay]
    ;[next[index], next[target]] = [next[target], next[index]]
    writeRelayRoutes(next)
  }
  const removeRoute = (index: number) =>
    writeRelayRoutes(split.relay.filter((_, i) => i !== index))
  const addRoute = () =>
    writeRelayRoutes([
      ...split.relay,
      routesOnly
        ? {
            incoming_path: '/v1/chat/completions',
            upstream_path: '/v1/chat/completions',
            converter: 'none',
            mode: 'proxy',
          }
        : { incoming_path: '/v1/embeddings', mode: 'reject' },
    ])

  const switchMode = (next: string) => {
    if (next === mode) return
    if (next === 'json') {
      setJsonText(invalidTable ? storedText : JSON.stringify(routing, null, 2))
      setMode('json')
      return
    }
    if (invalidTable) {
      toast.error(t('Fix the JSON before switching to the visual editor'))
      return
    }
    setMode('visual')
  }

  const changeJson = (text: string) => {
    setJsonText(text)
    const parsed = parseChannelRouting(text)
    if (parsed) {
      write(parsed)
      return
    }
    // Keep the broken text in the form so saving reports it on this tab.
    form.setValue('channel_routing', text, {
      shouldDirty: true,
      shouldValidate: true,
    })
  }

  const runProbe = async () => {
    if (channelId === null) return
    setProbing(true)
    try {
      const res = await probeChannelProtocols(
        channelId,
        probeModel.trim() || undefined
      )
      if (!res.success || !res.data) {
        toast.error(res.message || t('Probe failed'))
        return
      }
      const result = res.data
      setProbe(result)
      // The probe endpoint stored the result; carry it in the form so a
      // later save does not restore the previous one.
      const nextSettings = { ...parseChannelOtherSettings(settingsText) }
      nextSettings.upstream_protocol_probe = result
      form.setValue('settings', JSON.stringify(nextSettings))
      if (stored) {
        form.setValue(
          'channel_routing',
          stringifyChannelRouting({ ...stored, probe: result })
        )
      }
      queryClient.invalidateQueries({ queryKey: channelsQueryKeys.lists() })
    } catch (error) {
      toast.error(error instanceof Error ? error.message : t('Probe failed'))
    } finally {
      setProbing(false)
    }
  }

  const otherEndpoints = useMemo(
    () =>
      nonGovernedEndpoints(
        type,
        getChannelEndpointSupport(type, routingText).endpoints
      ),
    [type, routingText]
  )
  const routingError = useFormState({
    control: form.control,
    name: 'channel_routing',
  }).errors.channel_routing

  let statusLabel: string
  if (!hasTable) statusLabel = t('Type defaults')
  else if (edited) statusLabel = t('Changed; saved with the channel')
  else if (routing.confirmed_at) {
    statusLabel = t('Confirmed {{time}}', {
      time: new Date(routing.confirmed_at * 1000).toLocaleString(),
    })
  } else statusLabel = t('Routing table stored')

  return (
    <SectionCard
      title={t('Channel routing')}
      icon={<Route className='h-4 w-4' />}
    >
      <div className='flex flex-wrap items-center justify-between gap-2'>
        <p className='text-muted-foreground text-xs'>
          {t(
            'Decides how each request path reaches this channel’s upstream: the channel adapter, a proxy route (optionally converting the protocol), or not served.'
          )}
        </p>
        <span data-routing-status=''>
          <StatusBadge
            label={statusLabel}
            variant={hasTable ? (edited ? 'info' : 'success') : 'neutral'}
            size='sm'
            copyable={false}
          />
        </span>
      </div>
      {!hasTable && (
        <p className='text-muted-foreground text-xs'>
          {t(
            'No routing table is stored; the channel follows its type defaults: the channel adapter serves every path it supports. Any change below stores the whole table when you save the channel.'
          )}
        </p>
      )}

      {supportsRoutingPresets(type) && (
        <div className='space-y-2'>
          <Label>{t('Presets')}</Label>
          <div
            className='flex flex-wrap gap-2'
            role='group'
            aria-label={t('Presets')}
          >
            {ROUTING_PRESETS.map((preset) => (
              <Button
                key={preset}
                type='button'
                size='sm'
                variant={currentPreset === preset ? 'default' : 'outline'}
                aria-pressed={currentPreset === preset}
                data-preset={preset}
                onClick={() => write(applyRoutingPreset(routing, preset, type))}
              >
                {t(PRESET_LABELS[preset])}
                {recommended === preset && (
                  <Badge variant='secondary' className='ml-1.5'>
                    {t('Recommended')}
                  </Badge>
                )}
              </Button>
            ))}
          </div>
        </div>
      )}

      {canProbe && (
        <div className='space-y-2 rounded-lg border p-3'>
          <div className='flex flex-col gap-2 sm:flex-row sm:items-end'>
            <div className='grid flex-1 gap-1.5'>
              <Label htmlFor='routing-probe-model'>{t('Probe model')}</Label>
              <Input
                id='routing-probe-model'
                value={probeModel}
                placeholder={t('Default: test model or first model')}
                onChange={(event) => setProbeModel(event.target.value)}
              />
            </div>
            <Button
              type='button'
              variant='outline'
              onClick={() => void runProbe()}
              disabled={probing}
            >
              {probing ? (
                <Loader2 className='mr-1.5 size-4 animate-spin' />
              ) : (
                <Radar className='mr-1.5 size-4' aria-hidden='true' />
              )}
              {t('Re-probe')}
            </Button>
          </div>
          {latestProbe ? (
            <div className='space-y-1.5'>
              <p className='text-muted-foreground text-xs'>
                {t('Last probe')}:{' '}
                {new Date(latestProbe.probed_at * 1000).toLocaleString()} ·{' '}
                {t('Upstream model')}: {latestProbe.model}
              </p>
              <div className='flex flex-wrap gap-1.5'>
                {latestProbe.items.map((item) => (
                  <span key={item.protocol} data-probe={item.protocol}>
                    <StatusBadge
                      label={`${item.protocol}: ${t(VERDICT_BADGE[item.verdict].label)}`}
                      variant={VERDICT_BADGE[item.verdict].variant}
                      size='sm'
                      copyable={false}
                    />
                  </span>
                ))}
              </div>
              <p className='text-muted-foreground text-xs'>
                {recommended
                  ? t('Recommended preset: {{preset}}', {
                      preset: t(PRESET_LABELS[recommended]),
                    })
                  : t('No preset matches the probe results.')}
              </p>
            </div>
          ) : (
            <p className='text-muted-foreground text-xs'>
              {t(
                'Probing tries each conversation entry against the upstream and recommends a preset. It changes nothing by itself.'
              )}
            </p>
          )}
        </div>
      )}

      <div className='space-y-2'>
        <Label>{t('Other paths')}</Label>
        <RadioGroup
          value={effectiveDefault(routing)}
          onValueChange={(value) =>
            write({ ...routing, default: value as 'adapter' | 'reject' })
          }
          className='flex flex-wrap gap-4'
          aria-label={t('Other paths')}
        >
          <div className='flex items-center gap-2'>
            <RadioGroupItem value='adapter' id='routing-default-adapter' />
            <Label htmlFor='routing-default-adapter' className='font-normal'>
              {t('Channel adapter')}
            </Label>
          </div>
          <div className='flex items-center gap-2'>
            <RadioGroupItem value='reject' id='routing-default-reject' />
            <Label htmlFor='routing-default-reject' className='font-normal'>
              {t('Not served')}
            </Label>
          </div>
        </RadioGroup>
        <p className='text-muted-foreground text-xs'>
          {isCustom
            ? t(
                'Paths no route matches. For Custom channels the adapter forwards them to the Base URL unchanged.'
              )
            : t(
                'Paths no route matches: the channel adapter handles them as usual, or the channel does not serve them.'
              )}
        </p>
        {effectiveDefault(routing) === 'adapter' &&
          otherEndpoints &&
          otherEndpoints.length > 0 && (
            <div className='space-y-1.5'>
              <p className='text-muted-foreground text-xs'>
                {t('Other endpoints of this channel type')}
              </p>
              <div className='flex flex-wrap gap-1.5'>
                {otherEndpoints.map((endpoint) => (
                  <Badge key={endpoint} variant='secondary'>
                    {t(endpointLabel(endpoint))}
                  </Badge>
                ))}
              </div>
            </div>
          )}
      </div>

      {!routesOnly && passThrough && (
        <p className='text-muted-foreground text-xs'>
          {t(
            'Request body pass-through is on, so this channel never falls back to Chat.'
          )}
        </p>
      )}

      <Tabs value={mode} onValueChange={switchMode} className='gap-3'>
        <TabsList className='self-start'>
          <TabsTrigger value='visual'>{t('Visual editor')}</TabsTrigger>
          <TabsTrigger value='json'>JSON</TabsTrigger>
        </TabsList>
        <TabsContent value='visual' className='space-y-3'>
          {split.relay.length === 0 && (
            <p className='text-muted-foreground rounded-lg border border-dashed p-4 text-center text-sm'>
              {t('No routes; every path follows “Other paths”.')}
            </p>
          )}
          {split.relay.map((route, index) => (
            <RouteCard
              key={index}
              route={route}
              index={index}
              total={split.relay.length}
              channelType={type}
              onChange={(next) => updateRoute(index, next)}
              onMove={(delta) => moveRoute(index, delta)}
              onRemove={() => removeRoute(index)}
            />
          ))}
          <Button type='button' variant='outline' size='sm' onClick={addRoute}>
            <Plus className='mr-1.5 size-4' aria-hidden='true' />
            {t('Add route')}
          </Button>

          {isCustom && (
            <div className='space-y-3 rounded-lg border p-4'>
              <div>
                <div className='text-sm font-medium'>
                  {t('Management endpoints')}
                </div>
                <p className='text-muted-foreground text-xs'>
                  {t(
                    'Optional. Used for fetching the model list and querying balance; they do not accept relay requests.'
                  )}
                </p>
              </div>
              <div className='grid gap-3 sm:grid-cols-2'>
                <div className='space-y-1.5'>
                  <Label htmlFor='routing-models-path'>
                    {t('Model list upstream path')}
                  </Label>
                  <Input
                    id='routing-models-path'
                    value={split.modelListPath}
                    placeholder='/provider/v1/models'
                    onChange={(event) =>
                      writeRoutes(
                        setManagementRoute(
                          routes,
                          ADVANCED_CUSTOM_MODEL_LIST_PATH,
                          event.target.value
                        )
                      )
                    }
                  />
                </div>
                <div className='space-y-1.5'>
                  <Label htmlFor='routing-balance-path'>
                    {t('Balance upstream path')}
                  </Label>
                  <Input
                    id='routing-balance-path'
                    value={split.balancePath}
                    placeholder='/provider/balance'
                    onChange={(event) =>
                      writeRoutes(
                        setManagementRoute(
                          routes,
                          ADVANCED_CUSTOM_BALANCE_PATH,
                          event.target.value
                        )
                      )
                    }
                  />
                </div>
              </div>
            </div>
          )}
        </TabsContent>
        <TabsContent value='json' className='space-y-2'>
          <JsonCodeEditor
            value={jsonText}
            onChange={changeJson}
            heightClassName='h-[min(48vh,30rem)] min-h-[16rem]'
            ariaLabel={t('Routing table JSON')}
            aria-invalid={Boolean(routingError)}
          />
        </TabsContent>
      </Tabs>

      {routingError?.message && (
        <p className='text-destructive text-xs' role='alert'>
          {t(routingError.message)}
        </p>
      )}
    </SectionCard>
  )
}

type RouteCardProps = {
  route: ChannelRoute
  index: number
  total: number
  channelType: number
  onChange: (route: ChannelRoute) => void
  onMove: (delta: number) => void
  onRemove: () => void
}

function RouteCard({
  route,
  index,
  total,
  channelType,
  onChange,
  onMove,
  onRemove,
}: RouteCardProps) {
  const { t } = useTranslation()
  const [customIncoming, setCustomIncoming] = useState(
    !ADVANCED_CUSTOM_INCOMING_PATH_OPTIONS.includes(route.incoming_path)
  )
  const [passthroughWarningOpen, setPassthroughWarningOpen] = useState(false)
  const id = `routing-route-${index}`
  const routesOnly = routesOnlyChannelType(channelType)
  const converter = route.converter || 'none'
  const converterOptions = ADVANCED_CUSTOM_CONVERTER_OPTIONS.filter((option) =>
    isAdvancedCustomConverterPathAllowed(route.incoming_path, option.value)
  )
  const authMode = !route.auth?.type ? 'default' : route.auth.type

  const setIncoming = (path: string) => {
    const next: ChannelRoute = { ...route, incoming_path: path }
    if (
      route.mode === 'proxy' &&
      !isAdvancedCustomConverterPathAllowed(
        path,
        converter as AdvancedCustomConverter
      )
    ) {
      next.converter = 'none'
    }
    if (next.fallback_to_chat && !routeAllowsChatFallback(channelType, next)) {
      delete next.fallback_to_chat
    }
    onChange(next)
  }

  return (
    <div
      className='bg-card space-y-3 rounded-lg border p-4'
      data-route-index={index}
      data-route-path={route.incoming_path}
    >
      <div className='flex items-center justify-between gap-2'>
        <div className='text-sm font-medium'>
          {t('Route')} {index + 1}
          <span className='text-muted-foreground ml-2 font-mono text-xs'>
            {route.incoming_path}
            {route.models?.length ? ` · ${route.models.join(', ')}` : ''}
          </span>
        </div>
        <div className='flex gap-1'>
          <Button
            type='button'
            variant='ghost'
            size='icon'
            className='size-7'
            disabled={index === 0}
            aria-label={t('Move up')}
            onClick={() => onMove(-1)}
          >
            <ArrowUp className='size-4' aria-hidden='true' />
          </Button>
          <Button
            type='button'
            variant='ghost'
            size='icon'
            className='size-7'
            disabled={index === total - 1}
            aria-label={t('Move down')}
            onClick={() => onMove(1)}
          >
            <ArrowDown className='size-4' aria-hidden='true' />
          </Button>
          <Button
            type='button'
            variant='ghost'
            size='icon'
            className='text-destructive size-7'
            aria-label={t('Delete route')}
            onClick={onRemove}
          >
            <Trash2 className='size-4' aria-hidden='true' />
          </Button>
        </div>
      </div>

      <div className='grid gap-3 sm:grid-cols-2'>
        <div className='space-y-1.5'>
          <Label htmlFor={`${id}-incoming`}>{t('Inbound endpoint')}</Label>
          <Select
            value={customIncoming ? CUSTOM_INCOMING : route.incoming_path}
            onValueChange={(next) => {
              if (next === CUSTOM_INCOMING) {
                setCustomIncoming(true)
                return
              }
              setCustomIncoming(false)
              setIncoming(next)
            }}
          >
            <SelectTrigger id={`${id}-incoming`} className='w-full'>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {ADVANCED_CUSTOM_INCOMING_PATH_OPTIONS.map((path) => (
                <SelectItem key={path} value={path}>
                  {t(incomingPathLabel(path))}
                  <span className='text-muted-foreground ml-2 font-mono text-xs'>
                    {path}
                  </span>
                </SelectItem>
              ))}
              <SelectItem value={CUSTOM_INCOMING}>{t('Other path')}</SelectItem>
            </SelectContent>
          </Select>
          {customIncoming && (
            <Input
              value={route.incoming_path}
              placeholder='/v1/...'
              aria-label={t('Inbound path')}
              onChange={(event) => setIncoming(event.target.value)}
            />
          )}
        </div>

        <div className='space-y-1.5'>
          <Label id={`${id}-mode-label`}>{t('Handling')}</Label>
          <div
            className='flex flex-wrap gap-1.5'
            role='group'
            aria-labelledby={`${id}-mode-label`}
          >
            {(['adapter', 'proxy', 'reject'] as const).map((value) => (
              <Button
                key={value}
                type='button'
                size='sm'
                variant={route.mode === value ? 'default' : 'outline'}
                aria-pressed={route.mode === value}
                data-mode={value}
                onClick={() =>
                  onChange(changeRouteMode(route, value, channelType))
                }
              >
                {t(MODE_LABELS[value])}
              </Button>
            ))}
          </div>
        </div>

        {route.mode === 'proxy' && (
          <>
            <div className='space-y-1.5'>
              <Label htmlFor={`${id}-converter`}>{t('Conversion')}</Label>
              <Select
                value={converter}
                onValueChange={(next) => {
                  const updated: ChannelRoute = { ...route, converter: next }
                  if (next !== 'none') delete updated.pass_through_body_enabled
                  onChange(updated)
                }}
              >
                <SelectTrigger id={`${id}-converter`} className='w-full'>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {converterOptions.map((option) => (
                    <SelectItem key={option.value} value={option.value}>
                      {t(option.label)}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
            <div className='space-y-1.5'>
              <Label htmlFor={`${id}-upstream`}>{t('Upstream path')}</Label>
              <Input
                id={`${id}-upstream`}
                value={route.upstream_path ?? ''}
                placeholder='/v1/chat/completions'
                onChange={(event) =>
                  onChange({ ...route, upstream_path: event.target.value })
                }
              />
            </div>
            <div className='space-y-1.5'>
              <Label htmlFor={`${id}-auth`}>{t('Authentication')}</Label>
              <Select
                value={authMode}
                onValueChange={(next) => {
                  const updated: ChannelRoute = { ...route }
                  if (next === 'default') delete updated.auth
                  else if (next === 'none') updated.auth = { type: 'none' }
                  else
                    updated.auth = {
                      type: next,
                      name:
                        route.auth?.name ||
                        (next === 'header' ? 'Authorization' : 'key'),
                      value:
                        route.auth?.value ||
                        (next === 'header' ? 'Bearer {api_key}' : '{api_key}'),
                    }
                  onChange(updated)
                }}
              >
                <SelectTrigger id={`${id}-auth`} className='w-full'>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value='default'>
                    {t('Default (Authorization: Bearer key)')}
                  </SelectItem>
                  <SelectItem value='header'>{t('Custom header')}</SelectItem>
                  <SelectItem value='query'>{t('Query parameter')}</SelectItem>
                  <SelectItem value='none'>{t('No authentication')}</SelectItem>
                </SelectContent>
              </Select>
            </div>
            {(authMode === 'header' || authMode === 'query') && (
              <div className='grid grid-cols-2 gap-2'>
                <div className='space-y-1.5'>
                  <Label htmlFor={`${id}-auth-name`}>{t('Name')}</Label>
                  <Input
                    id={`${id}-auth-name`}
                    value={route.auth?.name ?? ''}
                    onChange={(event) =>
                      onChange({
                        ...route,
                        auth: { ...route.auth, name: event.target.value },
                      })
                    }
                  />
                </div>
                <div className='space-y-1.5'>
                  <Label htmlFor={`${id}-auth-value`}>{t('Value')}</Label>
                  <Input
                    id={`${id}-auth-value`}
                    value={route.auth?.value ?? ''}
                    onChange={(event) =>
                      onChange({
                        ...route,
                        auth: { ...route.auth, value: event.target.value },
                      })
                    }
                  />
                </div>
              </div>
            )}
            {converter === 'none' && (
              <div className='flex items-start justify-between gap-3 rounded-md border p-3 sm:col-span-2'>
                <div className='space-y-0.5'>
                  <Label htmlFor={`${id}-passthrough`}>
                    {t('Pass through request body')}
                  </Label>
                  <p className='text-muted-foreground text-xs'>
                    {t(
                      'Forward the client request body unchanged for this route. Model mapping, parameter overrides and field filtering are skipped.'
                    )}
                  </p>
                </div>
                <Switch
                  id={`${id}-passthrough`}
                  checked={route.pass_through_body_enabled === true}
                  onCheckedChange={(checked) => {
                    if (checked) setPassthroughWarningOpen(true)
                    else {
                      const updated = { ...route }
                      delete updated.pass_through_body_enabled
                      onChange(updated)
                    }
                  }}
                />
                <PassthroughWarningDialog
                  open={passthroughWarningOpen}
                  onOpenChange={setPassthroughWarningOpen}
                  handleConfirm={() => {
                    onChange({ ...route, pass_through_body_enabled: true })
                    setPassthroughWarningOpen(false)
                  }}
                />
              </div>
            )}
          </>
        )}

        <ModelsInput
          id={`${id}-models`}
          models={route.models ?? []}
          onCommit={(models) => {
            const updated = { ...route }
            if (models.length > 0) updated.models = models
            else delete updated.models
            onChange(updated)
          }}
        />

        {!routesOnly && routeAllowsChatFallback(channelType, route) && (
          <div className='flex items-start justify-between gap-3 rounded-md border p-3 sm:col-span-2'>
            <div className='space-y-0.5'>
              <Label htmlFor={`${id}-fallback`}>
                {t('Fall back to Chat on this channel')}
              </Label>
              <p className='text-muted-foreground text-xs'>
                {t(
                  'When the request fails with a format or server error, retry once on this channel through Chat (the Chat entry retries through the channel adapter). Never with request body pass-through.'
                )}
              </p>
            </div>
            <Switch
              id={`${id}-fallback`}
              checked={route.fallback_to_chat === true}
              onCheckedChange={(checked) => {
                const updated = { ...route }
                if (checked) updated.fallback_to_chat = true
                else delete updated.fallback_to_chat
                onChange(updated)
              }}
            />
          </div>
        )}
      </div>
    </div>
  )
}

/** Models as free text, committed on blur so commas can be typed. */
function ModelsInput({
  id,
  models,
  onCommit,
}: {
  id: string
  models: string[]
  onCommit: (models: string[]) => void
}) {
  const { t } = useTranslation()
  const joined = models.join(', ')
  const [draft, setDraft] = useState<string | null>(null)
  const commit = () => {
    if (draft === null) return
    const next = draft
      .split(/[,\n]/)
      .map((model) => model.trim())
      .filter(Boolean)
    setDraft(null)
    if (next.join(', ') !== joined) onCommit(next)
  }
  return (
    <div className='space-y-1.5 sm:col-span-2'>
      <Label htmlFor={id}>{t('Models')}</Label>
      <Input
        id={id}
        value={draft ?? joined}
        placeholder={t('Empty = all models of this channel')}
        onChange={(event) => setDraft(event.target.value)}
        onBlur={commit}
        onKeyDown={(event) => {
          if (event.key === 'Enter') {
            event.preventDefault()
            commit()
          }
        }}
      />
      <p className='text-muted-foreground text-xs'>
        {t(
          'Comma separated; prefix re: for a regular expression. A route for all models must come after model-specific routes of the same endpoint.'
        )}
      </p>
    </div>
  )
}
