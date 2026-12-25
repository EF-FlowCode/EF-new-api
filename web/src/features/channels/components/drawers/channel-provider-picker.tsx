import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { getLobeIcon } from '@/lib/lobe-icon'
import { cn } from '@/lib/utils'
import { Badge } from '@/components/ui/badge'
import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from '@/components/ui/command'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { getChannelTypeIcon } from '../../lib'
import {
  CHANNEL_PROVIDER_FILTERS,
  customChannelTypeFromSearch,
  filterChannelProviders,
  listChannelProviders,
  type ChannelProviderFilter,
} from '../../lib/channel-providers'

type ChannelProviderPickerProps = {
  isCreating: boolean
  /** The selected type, or null while a new channel has none yet. */
  currentType: number | null
  disabled: boolean
  onSelect: (type: number) => void
}

function ProviderLogo({ type }: { type: number }) {
  return (
    <span className='bg-muted flex size-8 shrink-0 items-center justify-center rounded-lg border'>
      {getLobeIcon(`${getChannelTypeIcon(type)}.Color`, 18)}
    </span>
  )
}

const ITEM_CLASS =
  'data-[selected=true]:border-primary/50 data-[selected=true]:bg-primary/5 data-[selected=true]:text-foreground min-h-24 flex-col items-stretch justify-between gap-2.5 rounded-lg border p-3'

/**
 * eflow: provider selection grid (upstream channel-provider-picker without the
 * plugin system). New channels start here; existing ones open it from the
 * drawer header to switch type.
 */
export function ChannelProviderPicker(props: ChannelProviderPickerProps) {
  const { t } = useTranslation()
  const [search, setSearch] = useState('')
  const [filter, setFilter] = useState<ChannelProviderFilter>('all')

  const entries = useMemo(
    () =>
      listChannelProviders({
        isCreating: props.isCreating,
        currentType: props.currentType,
      }),
    [props.isCreating, props.currentType]
  )
  const options = useMemo(
    () => filterChannelProviders(entries, filter, search, (key) => t(key)),
    [entries, filter, search, t]
  )
  const customType = customChannelTypeFromSearch(search, filter, entries)

  const filterLabels: Record<ChannelProviderFilter, string> = {
    all: t('All'),
    builtin: t('Built-in'),
    custom: t('Custom'),
    media: t('Media / private'),
  }
  const currentId =
    props.currentType != null ? `type:${props.currentType}` : undefined

  return (
    <Tabs
      value={filter}
      onValueChange={(value) => setFilter(value as ChannelProviderFilter)}
      className='flex min-h-0 flex-1 flex-col gap-3 p-3 sm:p-4'
    >
      <TabsList
        aria-label={t('Provider source')}
        className='h-auto max-w-full shrink-0 flex-wrap justify-start'
      >
        {CHANNEL_PROVIDER_FILTERS.map((value) => (
          <TabsTrigger key={value} value={value} className='flex-none px-3'>
            {filterLabels[value]}
          </TabsTrigger>
        ))}
      </TabsList>
      {/* One panel for every filter keeps the search text and list state. */}
      <TabsContent value={filter} className='flex min-h-0 flex-1 flex-col'>
        <Command
          label={t('Search providers or type numbers')}
          defaultValue={currentId}
          shouldFilter={false}
          className='min-h-0 flex-1 bg-transparent'
        >
          <CommandInput
            autoFocus
            value={search}
            onValueChange={setSearch}
            placeholder={t('Search providers or type numbers')}
            aria-label={t('Search providers or type numbers')}
          />
          <CommandList className='mt-3 max-h-none min-h-0 flex-1'>
            <CommandEmpty>{t('No matching provider')}</CommandEmpty>
            <CommandGroup className='[&_[cmdk-group-items]]:grid [&_[cmdk-group-items]]:gap-2.5 md:[&_[cmdk-group-items]]:grid-cols-2 lg:[&_[cmdk-group-items]]:grid-cols-3'>
              {options.map((option) => {
                const id = `type:${option.type}`
                const isCurrent = id === currentId
                const label = option.label.startsWith('#')
                  ? option.label
                  : t(option.label)
                const presentation = option.presentation
                const description = presentation
                  ? t(presentation.descriptionKey)
                  : undefined
                const detail = presentation?.detailKey
                  ? t(presentation.detailKey)
                  : undefined
                return (
                  <CommandItem
                    key={id}
                    value={id}
                    aria-label={`${label} #${option.type}`}
                    aria-current={isCurrent ? true : undefined}
                    data-checked={isCurrent}
                    disabled={props.disabled}
                    onSelect={() => props.onSelect(option.type)}
                    className={cn(ITEM_CLASS, isCurrent && 'border-primary')}
                  >
                    <span className='flex min-w-0 items-start gap-2.5'>
                      <ProviderLogo type={option.type} />
                      <span className='min-w-0 flex-1'>
                        <span className='flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1'>
                          <span
                            className='max-w-full truncate font-medium'
                            title={label}
                          >
                            {label}
                          </span>
                          {presentation?.badge && (
                            <Badge
                              variant='outline'
                              className={cn(
                                'rounded-md px-1.5 py-0 text-[10px] font-normal',
                                presentation.badge.tone === 'warning'
                                  ? 'border-amber-500/40 bg-amber-500/10 text-amber-700 dark:text-amber-400'
                                  : 'border-primary/30 bg-primary/10 text-primary'
                              )}
                            >
                              {t(presentation.badge.labelKey)}
                            </Badge>
                          )}
                        </span>
                        {description && (
                          <span
                            className='text-muted-foreground mt-1 line-clamp-2 text-xs leading-relaxed break-words'
                            title={detail || description}
                          >
                            {description}
                          </span>
                        )}
                      </span>
                    </span>
                    <span className='flex min-w-0 items-center gap-2'>
                      {isCurrent && (
                        <Badge className='rounded-md px-1.5 py-0 text-[10px] font-normal'>
                          {t('Current')}
                        </Badge>
                      )}
                      <span className='text-muted-foreground ml-auto shrink-0 text-[11px] tabular-nums'>
                        #{option.type}
                      </span>
                    </span>
                  </CommandItem>
                )
              })}
              {customType !== null && (
                <CommandItem
                  value={`custom:${customType}`}
                  aria-label={t('Use channel type {{type}}', {
                    type: customType,
                  })}
                  disabled={props.disabled}
                  onSelect={() => props.onSelect(customType)}
                  className={cn(ITEM_CLASS, 'flex-row items-center')}
                >
                  <ProviderLogo type={customType} />
                  <span className='min-w-0 flex-1 break-words'>
                    {t('Use channel type {{type}}', { type: customType })}
                  </span>
                </CommandItem>
              )}
            </CommandGroup>
          </CommandList>
        </Command>
      </TabsContent>
    </Tabs>
  )
}
