import {
  parseFlatTokenPriceExpr,
  ratioToFlatTokenPrices,
  type FlatTokenPrices,
} from '@/features/pricing/lib/flat-token-price'

/**
 * Pricing option maps as stored in the model ratio form: each value is a
 * JSON object of model name → stored value.
 */
export type PricingOptionMaps = {
  ModelPrice?: string
  ModelRatio?: string
  CacheRatio?: string
  CreateCacheRatio?: string
  CompletionRatio?: string
  ImageRatio?: string
  BatchInputRatio?: string
  AudioRatio?: string
  AudioCompletionRatio?: string
  BillingMode?: string
  BillingExpr?: string
}

export type PriceChangeLine = {
  /** i18n key of the price item. */
  label: string
  before: string | null
  after: string | null
}

export type ModelPriceChange = {
  model: string
  lines: PriceChangeLine[]
}

const OPTION_KEYS = [
  'ModelPrice',
  'ModelRatio',
  'CacheRatio',
  'CreateCacheRatio',
  'CompletionRatio',
  'ImageRatio',
  'BatchInputRatio',
  'AudioRatio',
  'AudioCompletionRatio',
  'BillingMode',
  'BillingExpr',
] as const

type OptionKey = (typeof OPTION_KEYS)[number]
export type ParsedOptions = Record<OptionKey, Record<string, unknown>>

const FLAT_PRICE_LABELS: Array<[keyof FlatTokenPrices, string]> = [
  ['inputPrice', 'Input price'],
  ['outputPrice', 'Output price'],
  ['cacheReadPrice', 'Cache read price'],
  ['cacheCreatePrice', 'Cache write price (5m/30m)'],
  ['cacheCreate1hPrice', 'Cache write price (1h)'],
  ['cacheCreate12hPrice', 'Cache write price (12h)'],
  ['imageInputPrice', 'Image input price'],
  ['imageOutputPrice', 'Image output price'],
  ['audioInputPrice', 'Audio input price'],
  ['audioOutputPrice', 'Audio output price'],
]

function parseMap(raw: string | undefined): Record<string, unknown> {
  if (!raw || !raw.trim()) return {}
  try {
    const parsed: unknown = JSON.parse(raw)
    return parsed && typeof parsed === 'object' && !Array.isArray(parsed)
      ? (parsed as Record<string, unknown>)
      : {}
  } catch {
    return {}
  }
}

export function parseOptions(options: PricingOptionMaps): ParsedOptions {
  return Object.fromEntries(
    OPTION_KEYS.map((key) => [key, parseMap(options[key])])
  ) as ParsedOptions
}

function text(value: unknown): string | undefined {
  if (value === undefined || value === null || value === '') return undefined
  return String(value)
}

/**
 * The prices a model is billed at, as label → displayed value. Ratios are
 * shown as the absolute USD prices they produce, like the pricing editor.
 */
function describeModelPrice(
  options: ParsedOptions,
  model: string
): Map<string, string> {
  const lines = new Map<string, string>()
  const addPrices = (prices: FlatTokenPrices) => {
    for (const [field, label] of FLAT_PRICE_LABELS) {
      const value = prices[field]
      if (value) lines.set(label, `$${value} / 1M`)
    }
  }
  const mode = text(options.BillingMode[model])
  const expression = text(options.BillingExpr[model])
  const fixedPrice = text(options.ModelPrice[model])
  const batch = text(options.BatchInputRatio[model])

  if ((mode === 'flat_price' || mode === 'tiered_expr') && expression) {
    const flat = parseFlatTokenPriceExpr(expression)
    if (flat) {
      lines.set('Billing Mode', 'Fixed token price')
      addPrices(flat)
    } else {
      lines.set('Billing Mode', 'Dynamic Pricing')
      lines.set('Billing expression', expression)
    }
  } else if (fixedPrice !== undefined) {
    lines.set('Billing Mode', 'Per Request')
    lines.set('Fixed price', `$${fixedPrice}`)
  } else if (text(options.ModelRatio[model]) !== undefined) {
    const prices = ratioToFlatTokenPrices({
      ratio: text(options.ModelRatio[model]),
      completionRatio: text(options.CompletionRatio[model]),
      cacheRatio: text(options.CacheRatio[model]),
      createCacheRatio: text(options.CreateCacheRatio[model]),
      imageRatio: text(options.ImageRatio[model]),
      audioRatio: text(options.AudioRatio[model]),
      audioCompletionRatio: text(options.AudioCompletionRatio[model]),
    })
    lines.set('Billing Mode', 'Token-based')
    addPrices(prices)
  } else if (expression) {
    // An expression saved without an expression mode does not bill yet.
    lines.set('Billing expression', expression)
  }
  if (batch !== undefined) lines.set('Batch input ratio', batch)
  return lines
}

/**
 * Per-model list of price items whose displayed value differs between the
 * saved options and the draft. Models whose stored values change without a
 * visible price change (for example JSON reformatting) are left out.
 */
export function buildModelPriceChanges(
  saved: PricingOptionMaps,
  draft: PricingOptionMaps
): ModelPriceChange[] {
  const before = parseOptions(saved)
  const after = parseOptions(draft)
  const models = new Set<string>()
  for (const key of OPTION_KEYS) {
    for (const name of Object.keys(before[key])) models.add(name)
    for (const name of Object.keys(after[key])) models.add(name)
  }
  const changes: ModelPriceChange[] = []
  for (const model of [...models].sort((a, b) => a.localeCompare(b))) {
    const touched = OPTION_KEYS.some(
      (key) =>
        JSON.stringify(before[key][model]) !== JSON.stringify(after[key][model])
    )
    if (!touched) continue
    const oldLines = describeModelPrice(before, model)
    const newLines = describeModelPrice(after, model)
    const labels = [...new Set([...oldLines.keys(), ...newLines.keys()])]
    const lines = labels
      .filter((label) => oldLines.get(label) !== newLines.get(label))
      .map((label) => ({
        label,
        before: oldLines.get(label) ?? null,
        after: newLines.get(label) ?? null,
      }))
    if (!lines.length) {
      // Raw JSON can also change fields which are inactive in the current
      // mode. Keep those edits visible and subject to confirmation.
      for (const key of OPTION_KEYS) {
        const oldValue = JSON.stringify(before[key][model]) ?? null
        const newValue = JSON.stringify(after[key][model]) ?? null
        if (oldValue !== newValue) {
          lines.push({ label: key, before: oldValue, after: newValue })
        }
      }
    }
    changes.push({ model, lines })
  }
  return changes
}
