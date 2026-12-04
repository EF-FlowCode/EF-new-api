import { formatBillingCurrencyFromUSD } from '@/lib/currency'
import type { PricingModel } from '../types'

// eflow: task-plugin models (e.g. seedance-2.5 on the Doubao plugin) are billed
// by the plugin's task rule, not by tokens. The backend evaluates that rule
// with the same evaluator submission uses and publishes only pre-group
// amounts; the market applies the group ratio, as billing does.
// When the rule is linear in seconds the backend publishes a per-second price
// per resolution (task_unit_pricing), shown instead of the example requests.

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
  /** 'second' for per-second rows, undefined for a whole example request. */
  unit?: 'second'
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

export function getTaskPriceRows(
  model: PricingModel,
  options: TaskPriceOptions = {}
): TaskPriceRow[] {
  const groupRatio = options.groupRatioMultiplier ?? 1
  if (model.task_unit_pricing?.rows?.length) {
    return model.task_unit_pricing.rows
      .filter((row) => validAmount(row.amount))
      .map((row) => {
        const price = row.amount * groupRatio
        return {
          key: 'unit-' + row.key,
          label: row.key,
          price,
          formatted: formatTaskPrice(price, options),
          unit: 'second' as const,
        }
      })
  }
  const plugins = Object.keys(model.task_price_examples ?? {}).sort()
  return plugins.flatMap((plugin) =>
    (model.task_price_examples?.[plugin] ?? [])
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
  )
}
