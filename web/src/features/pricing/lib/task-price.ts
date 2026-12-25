import { formatBillingCurrencyFromUSD } from '@/lib/currency'
import type { PricingModel, TaskPriceExample } from '../types'

// eflow: task-plugin models (e.g. seedance-2.5 on the Doubao plugin) are billed
// by the plugin's task rule, not by tokens. The backend evaluates that rule
// with the same evaluator submission uses and publishes only pre-group
// amounts; the market applies the group ratio, as billing does.
// When the rule is linear in seconds the backend publishes a per-second price
// per resolution; when it does not depend on seconds it publishes a per-call
// price per resolution (task_unit_pricing). Either replaces the example rows.

export type TaskPriceOptions = {
  groupRatioMultiplier?: number
  showRechargePrice?: boolean
  priceRate?: number
  usdExchangeRate?: number
}

export type TaskPriceRow = {
  key: string
  label: string
  price: number
  formatted: string
  unit?: 'second' | 'call'
}

function formatTaskPrice(price: number, options: TaskPriceOptions): string {
  const adjusted = options.showRechargePrice
    ? (price * (options.priceRate ?? 1)) / (options.usdExchangeRate ?? 1)
    : price
  return formatBillingCurrencyFromUSD(adjusted, {
    digitsLarge: 2,
    digitsSmall: 4,
    abbreviate: false,
  })
}

function validAmount(amount: number) {
  return Number.isFinite(amount) && amount >= 0
}

export function isTaskPricedModel(model: PricingModel): boolean {
  return (
    Boolean(model.task_unit_pricing?.rows?.length) ||
    Object.values(model.task_price_examples ?? {}).some(
      (examples) => examples.length > 0
    )
  )
}

export function isTaskUnitPriced(model: PricingModel): boolean {
  return Boolean(model.task_unit_pricing?.rows?.length)
}

function formatResolutionLabel(resolution: string) {
  return resolution.replace(/k$/i, 'K')
}

function exampleRows(
  plugin: string,
  examples: TaskPriceExample[],
  options: TaskPriceOptions
): TaskPriceRow[] {
  const groupRatio = options.groupRatioMultiplier ?? 1
  return examples
    .filter((example) => validAmount(example.amount))
    .map((example, index) => {
      const price = example.amount * groupRatio
      return {
        key: `${plugin}-${index}`,
        label: example.label,
        price,
        formatted: formatTaskPrice(price, options),
      }
    })
}

// When a task rule charges a fixed amount per resolution regardless of
// duration, its examples repeat a resolution with different durations at the
// same price. Collapse those examples to one row per resolution for the card
// and mark it per call; details keep every example. If any resolution's
// examples disagree on price, keep the raw example rows instead.
function collapseResolutionExamples(
  plugin: string,
  examples: TaskPriceExample[],
  options: TaskPriceOptions
): TaskPriceRow[] | null {
  if (examples.length === 0) return null
  const groupRatio = options.groupRatioMultiplier ?? 1
  const tiers = new Map<string, { amount: number; count: number }>()
  for (const example of examples) {
    if (!validAmount(example.amount)) return null
    const rawResolution = example.facts?.resolution
    if (typeof rawResolution !== 'string' || !rawResolution.trim()) return null
    const resolution = rawResolution.trim()
    const existing = tiers.get(resolution)
    if (existing) {
      if (existing.amount !== example.amount) return null
      existing.count += 1
    } else {
      tiers.set(resolution, { amount: example.amount, count: 1 })
    }
  }
  // A repeated resolution is the evidence that the amount does not depend on
  // the other example facts (such as duration). Without it, keep the examples.
  if (!Array.from(tiers.values()).some((tier) => tier.count > 1)) return null
  return Array.from(tiers, ([resolution, tier], index): TaskPriceRow => {
    const price = tier.amount * groupRatio
    return {
      key: `${plugin}-resolution-${index}`,
      label: formatResolutionLabel(resolution),
      price,
      formatted: formatTaskPrice(price, options),
      unit: 'call',
    }
  })
}

// Card rows: task-unit prices as published, otherwise examples collapsed by
// resolution when their prices are fixed per resolution.
export function getTaskCardRows(
  model: PricingModel,
  options: TaskPriceOptions = {}
): TaskPriceRow[] {
  if (model.task_unit_pricing?.rows?.length) {
    return getTaskPriceRows(model, options)
  }
  const examplesByPlugin = model.task_price_examples ?? {}
  return Object.keys(examplesByPlugin)
    .sort()
    .flatMap((plugin) => {
      const examples = examplesByPlugin[plugin] ?? []
      return (
        collapseResolutionExamples(plugin, examples, options) ??
        exampleRows(plugin, examples, options)
      )
    })
}

export function getTaskPriceRows(
  model: PricingModel,
  options: TaskPriceOptions = {}
): TaskPriceRow[] {
  const groupRatio = options.groupRatioMultiplier ?? 1
  if (model.task_unit_pricing?.rows?.length) {
    const unit = model.task_unit_pricing.unit === 'call' ? 'call' : 'second'
    return model.task_unit_pricing.rows
      .filter((row) => validAmount(row.amount))
      .map((row) => {
        const price = row.amount * groupRatio
        return {
          key: 'unit-' + row.key,
          label: formatResolutionLabel(row.key),
          price,
          formatted: formatTaskPrice(price, options),
          unit,
        }
      })
  }
  const plugins = Object.keys(model.task_price_examples ?? {}).sort()
  return plugins.flatMap((plugin) =>
    exampleRows(plugin, model.task_price_examples?.[plugin] ?? [], options)
  )
}
