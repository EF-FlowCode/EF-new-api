import { api } from '@/lib/api'
import {
  expressionVersion,
  toAmountExpression,
} from '@/features/pricing/lib/expression-units'
import {
  buildFlatTokenPriceExpr,
  parseFlatTokenPriceExpr,
} from '@/features/pricing/lib/flat-token-price'
import {
  type ParsedOptions,
  type PricingOptionMaps,
} from './price-change-review'
import {
  applyPricingSyncResolutions,
  getConfiguredBillingCategory,
  NUMERIC_SYNC_FIELDS,
  PRICING_OPTION_KEYS,
  type PricingOptionRecords,
  type ResolutionsMap,
} from './upstream-ratio-sync-helpers'

export type Sample = { input: number; output: number; cached: number }
export type PreviewResult = {
  amount?: number
  tier?: string
  reason?: 'invalid' | 'context' | 'missing'
}
export const defaultSample = { input: 1000, output: 500, cached: 0 }
export function validSample(sample: Sample) {
  return (
    sample.cached <= sample.input &&
    Object.values(sample).every(
      (v) => Number.isInteger(v) && v >= 0 && v <= 1_000_000_000
    )
  )
}

export function previewRule(options: ParsedOptions, model: string) {
  const mode = options.BillingMode[model]
  if (mode === 'flat_price' || mode === 'tiered_expr') {
    const expression = options.BillingExpr[model]
    return {
      model,
      mode,
      expression: typeof expression === 'string' ? expression : '',
    }
  }
  if (mode && mode !== 'ratio') return { model, mode: 'unsupported' }
  const price = options.ModelPrice[model]
  if (price !== undefined)
    return {
      model,
      mode: 'price',
      price: typeof price === 'number' ? price : null,
    }
  const ratio = options.ModelRatio[model]
  const completion = options.CompletionRatio[model]
  const cache = options.CacheRatio[model]
  if (ratio === undefined)
    return { model, mode: options.BillingExpr[model] ? 'invalid' : 'missing' }
  if (
    [ratio, completion, cache].some(
      (v) => v !== undefined && typeof v !== 'number'
    )
  )
    return { model, mode: 'invalid' }
  return { model, mode: 'ratio', ratio, completion, cache }
}

export async function loadPreview(
  sample: Sample,
  rules: ReturnType<typeof previewRule>[],
  signal: AbortSignal
) {
  const out: PreviewResult[] = []
  for (let start = 0; start < rules.length; start += 32) {
    const part = rules.slice(start, start + 32)
    const response = await api.post<{
      success: boolean
      data: PreviewResult[]
    }>('/api/option/price-preview', { ...sample, rules: part }, { signal })
    if (!response.data.success || response.data.data?.length !== part.length)
      throw new Error('Invalid preview')
    out.push(...response.data.data)
  }
  return out
}

export function priceOptions(records: PricingOptionRecords): PricingOptionMaps {
  return Object.fromEntries(
    PRICING_OPTION_KEYS.map((key) => [
      key === 'billing_setting.billing_mode'
        ? 'BillingMode'
        : key === 'billing_setting.billing_expr'
          ? 'BillingExpr'
          : key,
      JSON.stringify(records[key]),
    ])
  )
}

// The source is immutable. A conversion applies only to monetary values,
// never token thresholds, relative multipliers or previous preview results.
export function prepareSync(
  current: PricingOptionRecords,
  source: ResolutionsMap,
  divisor: number
) {
  const selected: ResolutionsMap = Object.create(null)
  const invalid: string[] = []
  const protectedModels = new Set<string>()
  for (const [model, original] of Object.entries(source)) {
    const fields = { ...original }
    const mode = current['billing_setting.billing_mode'][model]
    const category = getConfiguredBillingCategory(model, current)
    if (
      category ||
      current['billing_setting.billing_expr'][model] !== undefined
    )
      protectedModels.add(model)
    let bad =
      !model.trim() ||
      !Number.isFinite(divisor) ||
      divisor <= 0 ||
      (mode !== undefined &&
        !['ratio', 'flat_price', 'tiered_expr', ''].includes(String(mode)))
    for (const [field, value] of Object.entries(fields)) {
      if (!NUMERIC_SYNC_FIELDS.has(field)) {
        if (!['billing_expr', 'billing_mode'].includes(field)) bad = true
        continue
      }
      if (typeof value !== 'number' || !Number.isFinite(value) || value < 0) {
        bad = true
        break
      }
      if (['model_price', 'model_ratio', 'batch_input_ratio'].includes(field)) {
        const converted = value / divisor
        if (!Number.isFinite(converted) || (value > 0 && converted === 0))
          bad = true
        fields[field] = converted
      }
    }
    if ('billing_mode' in fields || 'billing_expr' in fields) {
      if (
        !['tiered_expr', 'flat_price'].includes(String(fields.billing_mode)) ||
        typeof fields.billing_expr !== 'string' ||
        !fields.billing_expr.trim()
      ) {
        bad = true
      } else if (divisor !== 1) {
        const flat = parseFlatTokenPriceExpr(fields.billing_expr)
        if (flat) {
          for (const key of Object.keys(flat) as (keyof typeof flat)[]) {
            const value = flat[key]
            if (!value) continue
            const converted = Number(value) / divisor
            if (
              !Number.isFinite(converted) ||
              (Number(value) > 0 && converted === 0)
            )
              bad = true
            flat[key] = String(converted)
          }
          fields.billing_expr = buildFlatTokenPriceExpr(flat) ?? ''
        } else {
          const { version, body } = expressionVersion(
            toAmountExpression(fields.billing_expr)
          )
          if (version !== 2) bad = true
          fields.billing_expr = `v2:(${body}\n) / ${divisor}`
        }
      }
    } else if (
      !('model_price' in fields) &&
      !('model_ratio' in fields) &&
      (category !== 'ratio' || current.ModelRatio[model] === undefined)
    ) {
      bad = true
    }
    if (bad) invalid.push(model)
    else selected[model] = fields
  }
  return {
    selected,
    invalid,
    protectedModels,
    next: applyPricingSyncResolutions(current, selected),
  }
}

export function priceDelta(before?: number, after?: number) {
  if (before == null || after == null || before === 0) return '—'
  const delta = (after / before - 1) * 100
  return Number.isFinite(delta)
    ? `${delta > 0 ? '+' : ''}${delta.toFixed(2)}%`
    : '—'
}
