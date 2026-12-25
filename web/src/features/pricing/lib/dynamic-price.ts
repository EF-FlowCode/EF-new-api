import { formatBillingCurrencyFromUSD } from '@/lib/currency'
import { TOKEN_UNIT_DIVISORS } from '../constants'
import type { PricingModel, TokenUnit } from '../types'
import {
  BILLING_PRICING_VARS,
  parseFlatTokenBillingExpr,
  parseTiersFromExpr,
  parseWeekdayPricing,
  splitBillingExprAndRequestRules,
  tryParseRequestRuleExpr,
  type BillingVar,
  type ParsedTier,
} from './billing-expr'
import {
  getTimePricingSummary,
  getZonedTimeParts,
  type TimePricingSummary,
} from './time-pricing'

export type WeekdaySchedule = NonNullable<
  ReturnType<typeof parseWeekdayPricing>
> & {
  activeIndex: number
}

export type DynamicPriceOptions = {
  selectedGroup?: string
  tokenUnit: TokenUnit
  showRechargePrice?: boolean
  priceRate?: number
  usdExchangeRate?: number
  groupRatioMultiplier?: number
  now?: Date
}

export type DynamicPriceEntry = {
  key: string
  field: string
  label: string
  shortLabel: string
  value: number
  formatted: string
  variable: BillingVar
}

export type DynamicTierPriceRow = {
  tier: ParsedTier
  entries: DynamicPriceEntry[]
  effectiveEntries: DynamicPriceEntry[]
}

export type DynamicPricingSummary = {
  tiers: ParsedTier[]
  tier: ParsedTier | null
  tierCount: number
  hasRequestRules: boolean
  isSpecialExpression: boolean
  rawExpression: string
  entries: DynamicPriceEntry[]
  primaryEntries: DynamicPriceEntry[]
  secondaryEntries: DynamicPriceEntry[]
  tierRows: DynamicTierPriceRow[]
  priceFields: DynamicPriceEntry[]
  timePricing: TimePricingSummary | null
  schedule: WeekdaySchedule | null
  currentEffectiveMultiplier: number
  effectiveEntries: DynamicPriceEntry[]
}

const PRIMARY_DYNAMIC_FIELDS = new Set(['inputPrice', 'outputPrice'])

export function isDynamicPricingModel(model: PricingModel): boolean {
  if (model.knowledge?.prices) return false
  return (
    model.billing_mode === 'tiered_expr' &&
    Boolean(model.billing_expr) &&
    !parseFlatTokenBillingExpr(model.billing_expr || '')
  )
}

export function getDynamicDisplayGroupRatio(
  model: PricingModel,
  selectedGroup?: string
): number {
  const groups = Array.isArray(model.enable_groups) ? model.enable_groups : []
  const ratios = model.group_ratio || {}
  if (groups.length === 0) return 1

  // 选了具体分组就用该分组的 ratio（与 formatPrice 的选组逻辑一致），
  // 否则回退到所有可用分组里的最低 ratio。
  if (
    selectedGroup &&
    groups.includes(selectedGroup) &&
    ratios[selectedGroup] !== undefined
  ) {
    return ratios[selectedGroup]
  }

  let minRatio = Number.POSITIVE_INFINITY
  for (const group of groups) {
    const ratio = ratios[group]
    if (ratio !== undefined && ratio < minRatio) {
      minRatio = ratio
    }
  }

  return minRatio === Number.POSITIVE_INFINITY ? 1 : minRatio
}

function applyRechargeRate(
  price: number,
  showWithRecharge: boolean,
  priceRate: number,
  usdExchangeRate: number
): number {
  if (!showWithRecharge) return price
  return (price * priceRate) / usdExchangeRate
}

export function formatDynamicUnitPrice(
  valuePerMillionTokens: number,
  options: DynamicPriceOptions
): string {
  const groupRatio = options.groupRatioMultiplier ?? 1
  const priceRate = options.priceRate ?? 1
  const usdExchangeRate = options.usdExchangeRate ?? 1
  const priceUSD =
    (valuePerMillionTokens * groupRatio) /
    TOKEN_UNIT_DIVISORS[options.tokenUnit]
  const displayPrice = applyRechargeRate(
    priceUSD,
    options.showRechargePrice ?? false,
    priceRate,
    usdExchangeRate
  )

  return formatBillingCurrencyFromUSD(displayPrice, {
    digitsLarge: 4,
    digitsSmall: 6,
    abbreviate: false,
  })
}

function getStandardTiers(model: PricingModel): ParsedTier[] {
  if (!isDynamicPricingModel(model)) return []
  const { billingExpr } = splitBillingExprAndRequestRules(
    model.billing_expr || ''
  )
  // A partial match would lose the time conditions and any outer multiplier.
  if (/\bweekday\s*\(/.test(billingExpr) && billingExpr.includes('?')) return []
  return parseTiersFromExpr(billingExpr)
}

export function getDynamicPricingTiers(model: PricingModel): ParsedTier[] {
  if (!isDynamicPricingModel(model)) return []
  const parsed = parseWeekdayPricing(model.billing_expr || '')
  return parsed ? [parsed.tier] : getStandardTiers(model)
}

export function scheduleRows(
  schedule: WeekdaySchedule,
  options: DynamicPriceOptions
) {
  return [...schedule.periods, null].map((period, index) => {
    const multiplier = period?.multiplier ?? 1
    return {
      period,
      multiplier,
      label: period ? schedule.peakLabel : schedule.tier.label,
      active: index === schedule.activeIndex,
      entries: getDynamicPriceEntries(schedule.tier, {
        ...options,
        groupRatioMultiplier: (options.groupRatioMultiplier ?? 1) * multiplier,
      }),
    }
  })
}

export function hasDynamicRequestRules(model: PricingModel): boolean {
  if (!isDynamicPricingModel(model)) return false
  const { requestRuleExpr } = splitBillingExprAndRequestRules(
    model.billing_expr || ''
  )
  return Boolean(tryParseRequestRuleExpr(requestRuleExpr || '')?.length)
}

export function getDynamicPriceEntries(
  tier: ParsedTier | null,
  options: DynamicPriceOptions
): DynamicPriceEntry[] {
  if (!tier) return []

  return BILLING_PRICING_VARS.flatMap((variable) => {
    if (!variable.field) return []
    const value = Number(tier[variable.field])
    if (!Number.isFinite(value) || value <= 0) return []

    const { label, shortLabel } = variable
    return [
      {
        key: variable.key,
        field: variable.field,
        label,
        shortLabel,
        value,
        formatted: formatDynamicUnitPrice(value, options),
        variable,
      },
    ]
  }).sort((a, b) => {
    const aPrimary = PRIMARY_DYNAMIC_FIELDS.has(a.field)
    const bPrimary = PRIMARY_DYNAMIC_FIELDS.has(b.field)
    if (aPrimary !== bPrimary) return aPrimary ? -1 : 1
    return 0
  })
}

export function getDynamicPricingSummary(
  model: PricingModel,
  options: DynamicPriceOptions
): DynamicPricingSummary | null {
  if (!isDynamicPricingModel(model)) return null

  const parsed = parseWeekdayPricing(model.billing_expr || '')
  let schedule: WeekdaySchedule | null = null
  if (parsed) {
    const local = getZonedTimeParts(options.now ?? new Date(), parsed.timezone)
    if (local) {
      const match = parsed.periods.findIndex(
        ({ startHour, endHour }) =>
          local.weekday >= 1 &&
          local.weekday <= 5 &&
          local.hour >= startHour &&
          local.hour < endHour
      )
      schedule = {
        ...parsed,
        activeIndex: match < 0 ? parsed.periods.length : match,
      }
    }
  }
  const active = schedule?.periods[schedule.activeIndex]
  const tiers = schedule
    ? [
        {
          ...schedule.tier,
          label: active ? schedule.peakLabel : schedule.tier.label,
        },
      ]
    : getStandardTiers(model)
  const tier = tiers[0] || null
  const timePricing = schedule
    ? {
        periods: schedule.periods,
        currentMultiplier: active?.multiplier ?? 1,
        timezones: [schedule.timezone],
        ruleCount: 1,
      }
    : getTimePricingSummary(model.billing_expr || '', options.now)
  const currentMultiplier = timePricing?.currentMultiplier ?? 1
  const currentEffectiveMultiplier =
    (options.groupRatioMultiplier ?? 1) * currentMultiplier
  const tierRows = tiers.map((currentTier) => ({
    tier: currentTier,
    entries: getDynamicPriceEntries(currentTier, options),
    effectiveEntries: getDynamicPriceEntries(currentTier, {
      ...options,
      groupRatioMultiplier: currentEffectiveMultiplier,
    }),
  }))
  const entries = tierRows[0]?.entries || []
  const effectiveEntries = tierRows[0]?.effectiveEntries || []
  const priceFields = Array.from(
    new Map(
      tierRows
        .flatMap((row) => row.entries)
        .map((entry) => [entry.field, entry])
    ).values()
  )
  const rawExpression = model.billing_expr || ''

  return {
    tiers,
    tier,
    tierCount: tiers.length,
    hasRequestRules: hasDynamicRequestRules(model),
    isSpecialExpression: rawExpression.trim().length > 0 && tiers.length === 0,
    rawExpression,
    entries,
    primaryEntries: effectiveEntries.filter((entry) =>
      PRIMARY_DYNAMIC_FIELDS.has(entry.field)
    ),
    secondaryEntries: effectiveEntries.filter(
      (entry) => !PRIMARY_DYNAMIC_FIELDS.has(entry.field)
    ),
    tierRows,
    priceFields,
    timePricing,
    schedule,
    currentEffectiveMultiplier,
    effectiveEntries,
  }
}
