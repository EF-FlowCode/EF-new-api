import {
  CHANNEL_PROVIDER_PRESENTATION,
  CHANNEL_TYPE_OPTIONS,
  CHANNEL_TYPE_SGLANG,
  CHANNEL_TYPE_VLLM,
  EFLOW_MEDIA_CHANNEL_TYPES,
  LEGACY_CHANNEL_TYPES,
  type ChannelProviderPresentation,
} from '../constants'

/**
 * eflow: the provider picker's catalogue (upstream channel-provider-picker,
 * rewritten for eflow's type ranges; no plugin or gateway entries).
 * - custom: Custom / Advanced Custom (8) and the vLLM / SGLang route presets
 * - media: eflow's private Ali media types 1001–1004
 * - builtin: every other type
 */
export type ChannelProviderCategory = 'builtin' | 'custom' | 'media'
export type ChannelProviderFilter = 'all' | ChannelProviderCategory

export const CHANNEL_PROVIDER_FILTERS: readonly ChannelProviderFilter[] = [
  'all',
  'builtin',
  'custom',
  'media',
]

const CUSTOM_PROVIDER_TYPES = new Set([
  8,
  CHANNEL_TYPE_VLLM,
  CHANNEL_TYPE_SGLANG,
])

/**
 * Not offered when creating a channel (still listed when editing one, and
 * still reachable by typing the type number): upstream hides OhMyGPT (7) and
 * the legacy Zhipu API (16); eflow also hides its legacy placeholder types.
 */
export const CHANNEL_TYPES_HIDDEN_ON_CREATE: ReadonlySet<number> = new Set([
  7,
  16,
  ...LEGACY_CHANNEL_TYPES,
])

export function getChannelProviderCategory(
  type: number
): ChannelProviderCategory {
  if (CUSTOM_PROVIDER_TYPES.has(type)) return 'custom'
  if (EFLOW_MEDIA_CHANNEL_TYPES.has(type)) return 'media'
  return 'builtin'
}

export type ChannelProviderOption = {
  type: number
  /** Untranslated label (an i18n key), or `#<type>` for unknown types. */
  label: string
  category: ChannelProviderCategory
  presentation?: ChannelProviderPresentation
}

/** Types the picker lists for this mode, before category and search. */
export function listChannelProviders(options: {
  isCreating: boolean
  currentType?: number | null
}): ChannelProviderOption[] {
  const entries: ChannelProviderOption[] = CHANNEL_TYPE_OPTIONS.filter(
    (option) =>
      !options.isCreating || !CHANNEL_TYPES_HIDDEN_ON_CREATE.has(option.value)
  ).map((option) => ({
    type: option.value,
    label: option.label,
    category: getChannelProviderCategory(option.value),
    presentation: CHANNEL_PROVIDER_PRESENTATION[option.value],
  }))
  // A channel saved with a type the list does not know keeps it selectable.
  const current = options.currentType
  if (
    current != null &&
    Number.isSafeInteger(current) &&
    current > 0 &&
    !entries.some((entry) => entry.type === current)
  ) {
    entries.push({
      type: current,
      label:
        CHANNEL_TYPE_OPTIONS.find((option) => option.value === current)
          ?.label ?? `#${current}`,
      category: getChannelProviderCategory(current),
      presentation: CHANNEL_PROVIDER_PRESENTATION[current],
    })
  }
  return entries
}

/** Category filter plus search by type number, label or translated label. */
export function filterChannelProviders(
  entries: ChannelProviderOption[],
  filter: ChannelProviderFilter,
  search: string,
  translate: (key: string) => string
): ChannelProviderOption[] {
  const keyword = search.trim().toLocaleLowerCase()
  return entries.filter((entry) => {
    if (filter !== 'all' && entry.category !== filter) return false
    if (!keyword) return true
    return `${entry.type} ${entry.label} ${translate(entry.label)}`
      .toLocaleLowerCase()
      .includes(keyword)
  })
}

/**
 * A positive integer typed into the search box that the listed entries do
 * not already offer becomes a "use channel type N" entry, so channels can
 * still be created with any numeric type (including ones hidden on create).
 */
export function customChannelTypeFromSearch(
  search: string,
  filter: ChannelProviderFilter,
  entries: ChannelProviderOption[]
): number | null {
  if (filter !== 'all' && filter !== 'custom') return null
  const text = search.trim()
  if (!/^\d+$/.test(text)) return null
  const type = Number(text)
  if (!Number.isSafeInteger(type) || type <= 0) return null
  if (entries.some((entry) => entry.type === type)) return null
  return type
}
