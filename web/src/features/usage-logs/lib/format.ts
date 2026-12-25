import type { StatusBadgeProps } from '@/components/status-badge'
import {
  BILLING_PRICING_VARS,
  normalizeTierLabel,
  parseTiersFromExpr,
  type ParsedTier,
} from '@/features/pricing/lib/billing-expr'
import { getTimePricingSummary } from '@/features/pricing/lib/time-pricing'
import {
  getCachePriceLabels,
  getCachePricingMode,
  getTierCachePricingMode,
} from './legacy-cache-pricing'
import type { UsageLog } from '../data/schema'
import type { BillingBreakdown, LogOtherData } from '../types'

export { normalizeTierLabel }

const PARAM_OVERRIDE_ACTION_MAP: Record<string, string> = {
  set: 'Set',
  delete: 'Delete',
  copy: 'Copy',
  move: 'Move',
  append: 'Append',
  prepend: 'Prepend',
  trim_prefix: 'Trim Prefix',
  trim_suffix: 'Trim Suffix',
  ensure_prefix: 'Ensure Prefix',
  ensure_suffix: 'Ensure Suffix',
  trim_space: 'Trim Space',
  to_lower: 'To Lower',
  to_upper: 'To Upper',
  replace: 'Replace',
  regex_replace: 'Regex Replace',
  set_header: 'Set Header',
  delete_header: 'Delete Header',
  copy_header: 'Copy Header',
  move_header: 'Move Header',
  pass_headers: 'Pass Headers',
  sync_fields: 'Sync Fields',
  return_error: 'Return Error',
}

/**
 * Get localized label for a param override action
 */
export function getParamOverrideActionLabel(
  action: string,
  t: (key: string) => string
): string {
  const key = PARAM_OVERRIDE_ACTION_MAP[action.toLowerCase()]
  return key ? t(key) : action
}

/**
 * Parse a param override audit line into action and content
 */
export function parseAuditLine(
  line: string
): { action: string; content: string } | null {
  if (typeof line !== 'string') return null
  const firstSpace = line.indexOf(' ')
  if (firstSpace <= 0) return { action: line, content: line }
  return {
    action: line.slice(0, firstSpace),
    content: line.slice(firstSpace + 1),
  }
}

/**
 * Check if the log is a violation fee log
 */
export function isViolationFeeLog(other: LogOtherData | null): boolean {
  if (!other) return false
  return (
    other.violation_fee === true ||
    Boolean(other.violation_fee_code) ||
    Boolean(other.violation_fee_marker)
  )
}

/**
 * Parse the 'other' field from JSON string to object
 */
export function parseLogOther(other: string): LogOtherData | null {
  if (!other) return null
  try {
    return JSON.parse(other) as LogOtherData
  } catch (error) {
    // eslint-disable-next-line no-console
    console.error('Failed to parse log other field:', error)
    return null
  }
}

/**
 * Render a log's `other.content_parts` (English source keys plus params, see
 * upstream #7712) in the viewer's language. Returns null for rows written
 * before structured content, so callers fall back to the stored `content`.
 */
export function renderLogContent(
  other: LogOtherData | null | undefined,
  t: (key: string, opts?: Record<string, unknown>) => string
): string | null {
  const parts = other?.content_parts
  if (!Array.isArray(parts) || parts.length === 0) return null
  if (parts.some((part) => !part || typeof part.key !== 'string' || !part.key))
    return null
  return parts.map((part) => t(part.key, part.params)).join(', ')
}

/**
 * Map the provider's reasoning effort to the status badge palette.
 * Unknown and explicitly disabled values stay neutral instead of implying a
 * successful/default effort level.
 */
export function getReasoningEffortVariant(
  effort: string | undefined
): StatusBadgeProps['variant'] {
  switch (effort?.trim().toLowerCase()) {
    case 'max':
    case 'xhigh':
    case 'high':
      return 'orange'
    case 'medium':
      return 'yellow'
    case 'low':
    case 'minimal':
      return 'green'
    case 'none':
    default:
      return 'grey'
  }
}

/**
 * Get time color based on duration (in seconds)
 */
export function getTimeColor(
  seconds: number
): 'success' | 'warning' | 'danger' {
  if (seconds < 10) return 'success'
  if (seconds < 30) return 'warning'
  return 'danger'
}

/**
 * Get first-response-token color based on latency (in seconds)
 */
export function getFirstResponseTimeColor(
  seconds: number
): 'success' | 'warning' | 'danger' {
  if (seconds < 5) return 'success'
  if (seconds < 10) return 'warning'
  return 'danger'
}

/**
 * Get throughput color based on generated tokens per second
 */
export function getThroughputColor(
  tokensPerSecond: number
): 'success' | 'warning' | 'danger' {
  if (tokensPerSecond >= 30) return 'success'
  if (tokensPerSecond >= 15) return 'warning'
  return 'danger'
}

/**
 * Get response color using throughput only when enough output tokens exist.
 */
export function getResponseTimeColor(
  seconds: number,
  completionTokens: number
): 'success' | 'warning' | 'danger' {
  if (completionTokens < 100 || seconds <= 0) return getTimeColor(seconds)
  return getThroughputColor(completionTokens / seconds)
}

/**
 * Format model name with mapping indicator
 */
export function formatModelName(log: UsageLog): {
  name: string
  isMapped: boolean
  actualModel?: string
  responseModel?: LogOtherData['response_model']
} {
  const other = parseLogOther(log.other)
  const isMapped = !!(
    other?.is_model_mapped &&
    other?.upstream_model_name &&
    other.upstream_model_name !== ''
  )

  return {
    name: log.model_name,
    isMapped,
    actualModel: isMapped ? other.upstream_model_name : undefined,
    responseModel: other?.response_model,
  }
}

/**
 * Decode a base64-encoded billing expression. Safely returns an empty string
 * when the input is missing or malformed (e.g. legacy logs without expr_b64).
 */
export function decodeBillingExprB64(exprB64: string | undefined): string {
  if (!exprB64) return ''
  try {
    const binaryString =
      typeof window !== 'undefined'
        ? window.atob(exprB64)
        : Buffer.from(exprB64, 'base64').toString('binary')
    const bytes = new Uint8Array(binaryString.length)

    for (let i = 0; i < binaryString.length; i++) {
      bytes[i] = binaryString.charCodeAt(i)
    }

    if (typeof TextDecoder !== 'undefined') {
      return new TextDecoder().decode(bytes)
    }

    return decodeURIComponent(
      Array.prototype.map
        .call(bytes, (byte: number) => '%' + byte.toString(16).padStart(2, '0'))
        .join('')
    )
  } catch {
    return ''
  }
}

/**
 * Resolve which parsed tier corresponds to the matched_tier label in a log
 * entry. Missing or unknown labels do not fall back to another tier because
 * that would display guessed unit prices.
 */
export function resolveMatchedTier(
  tiers: ParsedTier[],
  matchedLabel: string | undefined
): ParsedTier | null {
  if (tiers.length === 0) return null
  if (!matchedLabel) return null
  const found = tiers.find((tier) => {
    const l1 = normalizeTierLabel(tier.label)
    const l2 = normalizeTierLabel(matchedLabel)
    return l1 === l2 && l1 !== ''
  })
  return found || null
}

/**
 * eflow: 按上游 fc08b76f0 —— 表达式解析不出该档单价时（表达式缺失、无法解码、
 * 记录的档位不在当前表达式里），保留日志记录的计费分档名，不猜价格；没有
 * 记录分档时显示中性的「特殊计费表达式」。分档名与正常路径一样走 i18n，
 * 自定义名字命中不到翻译时原样显示。
 */
export function getUnresolvedTierText(
  other: Pick<LogOtherData, 'matched_tier'> | null | undefined,
  t: (key: string, opts?: Record<string, unknown>) => string
): string {
  const tier = other?.matched_tier?.trim()
  if (tier) return t(tier, { defaultValue: tier })
  return t('Special billing expression')
}

/**
 * Tiered pricing summary derived from an `other` log payload using the
 * billing-expression library. Returns null when the entry is not a tiered
 * billing log or the expression failed to parse.
 */
export interface TieredBillingSummary {
  tiers: ParsedTier[]
  tier: ParsedTier
  priceEntries: Array<{ field: string; shortLabel: string; price: number }>
}

/**
 * Whether the request payload reports any cache-related token usage. Used to
 * suppress cache pricing rows from the tiered breakdown when the request did
 * not exercise the cache path.
 */
export function hasAnyCacheTokens(
  other: LogOtherData | null | undefined
): boolean {
  if (!other) return false
  return (
    (other.cache_tokens || 0) > 0 ||
    (other.cache_creation_tokens || 0) > 0 ||
    (other.cache_creation_tokens_5m || 0) > 0 ||
    (other.cache_creation_tokens_1h || 0) > 0 ||
    (other.cache_creation_tokens_12h || 0) > 0
  )
}

export function getTieredBillingSummary(
  other: LogOtherData | null
): TieredBillingSummary | null {
  if (
    !other ||
    (other.billing_mode !== 'tiered_expr' &&
      other.billing_mode !== 'flat_price')
  )
    return null
  const exprStr = decodeBillingExprB64(other.expr_b64)
  if (!exprStr) return null
  const tiers = parseTiersFromExpr(exprStr)
  const tier = resolveMatchedTier(tiers, other.matched_tier)
  if (!tier) return null

  const cacheTokensPresent = hasAnyCacheTokens(other)

  const priceEntries: TieredBillingSummary['priceEntries'] = []
  for (const v of BILLING_PRICING_VARS) {
    if (!v.field) continue
    if (v.group === 'cache' && !cacheTokensPresent) continue
    const raw = tier[v.field as keyof ParsedTier]
    const price = Number(raw)
    if (Number.isFinite(price) && price > 0) {
      priceEntries.push({
        field: v.field,
        shortLabel: v.shortLabel,
        price,
      })
    }
  }
  return { tiers, tier, priceEntries }
}

/**
 * Calculate duration and return formatted result with color variant
 * @param submitTime - Submit timestamp
 * @param finishTime - Finish timestamp
 * @param unit - Unit of the timestamps ('seconds' or 'milliseconds')
 */
export function formatDuration(
  submitTime?: number,
  finishTime?: number,
  unit: 'seconds' | 'milliseconds' = 'milliseconds'
): { durationSec: number; variant: StatusBadgeProps['variant'] } | null {
  if (!submitTime || !finishTime) return null

  const durationSec =
    unit === 'milliseconds'
      ? (finishTime - submitTime) / 1000
      : finishTime - submitTime

  return { durationSec, variant: durationSec > 60 ? 'red' : 'green' }
}

// ============================================================================
// Billing formula breakdown (eflow)
//
// Reconstructs the per-variable cost breakdown shown in the log details
// dialog. All math is done client-side from fields the backend already
// writes into `other` — we DO NOT re-evaluate the billing expression. We
// only multiply already-known per-million-token unit prices by the
// already-known token counts. The matched_tier locks the tier in
// tiered_expr mode, so unit prices are deterministic.
// ============================================================================

/**
 * One term of the cost formula, e.g. `cr × $0.6/M`.
 *
 * varName is the symbol used in the expression (p / c / cr / cc / cc1h /
 * cc12h / img / img_o / ai / ao). pricePerMillionUSD is the unit price in USD per
 * 1,000,000 tokens. productUSD is `tokens * pricePerMillionUSD / 1e6`.
 */
export interface BillingFormulaTerm {
  varName: string
  varLabel: string // i18n key, e.g. 'Input', 'Output', 'Cache Read'
  tokens: number
  pricePerMillionUSD: number
  productUSD: number
}

export interface BillingTokenDeduction {
  varName: string
  tokens: number
}

export interface BillingTokenNormalization {
  varName: 'p' | 'c'
  rawTokens: number
  deductions: BillingTokenDeduction[]
  normalizedTokens: number
}

export interface BillingFormula {
  terms: BillingFormulaTerm[]
  tokenNormalizations: BillingTokenNormalization[]
  subtotalUSD: number
  /**
   * Time-of-day request-rule multiplier active at log.created_at (e.g. 2x
   * during 8:00~22:00). null when the expression has no time rule or the
   * multiplier is 1.
   */
  timeMultiplier: number | null
  groupRatio: number | null
  groupRatioIsUserExclusive: boolean
  totalUSD: number
  /**
   * cr / (p + cr + cc) — fraction in [0, 1]. null when there is no cache
   * activity (denominator would be zero).
   */
  cacheHitRate: number | null
}

export interface ImageTokenDetails {
  input: number
  output: number
}

/**
 * Resolve image token details across current and legacy log payloads.
 * Before image_input existed, the backend wrote input image tokens into the
 * misleadingly named image_output field.
 */
export function getImageTokenDetails(other: LogOtherData): ImageTokenDetails {
  if (other.image_input != null) {
    return {
      input: other.image_input || 0,
      output: other.image_output || 0,
    }
  }
  return {
    input: other.image_output || 0,
    output: 0,
  }
}

/**
 * Cache-write tokens billed at the 5m (cc) price, mirroring the backend's
 * NormalizeCacheCreationSplit: cache_creation_tokens is the write total, and
 * only the part not labelled 1h is a 5m write. Falling back to the total
 * would show a 1h-only write as both 5m and 1h.
 */
function getCacheCreation5mTokens(other: LogOtherData): number {
  const total = other.cache_creation_tokens || 0
  const tokens5m = other.cache_creation_tokens_5m || 0
  const tokens1h = other.cache_creation_tokens_1h || 0
  return tokens5m + Math.max(total - tokens5m - tokens1h, 0)
}

/**
 * Per-variable token counts pulled from a log entry.
 *
 * `p` follows the same auto-exclusion rules as the backend:
 *   - GPT-style usage: prompt_tokens already includes sub-categories, so
 *     subtract whichever sub-categories are separately priced.
 *   - Claude usage (other.claude === true): prompt_tokens is text-only
 *     already; sub-categories are reported separately.
 */
function extractTokensByVar(
  log: UsageLog,
  other: LogOtherData,
  pricesByVar: Record<string, number>
): {
  tokensByVar: Record<string, number>
  tokenNormalizations: BillingTokenNormalization[]
} {
  const isClaude = other.claude === true
  const cacheRead = other.cache_tokens || 0
  const cache5m = getCacheCreation5mTokens(other)
  const cache1h = other.cache_creation_tokens_1h || 0
  const audioIn = other.audio_input || 0
  const audioOut = other.audio_output || 0
  const imageTokens = getImageTokenDetails(other)
  const isSeparatelyPriced = (key: string) => (pricesByVar[key] ?? 0) > 0
  // OpenAI 12h cache writes are a subset of cache_creation_tokens. They leave
  // cc only when the expression prices cc12h, mirroring the backend.
  const cache12h =
    !isClaude && isSeparatelyPriced('cc12h')
      ? other.cache_creation_tokens_12h || 0
      : 0
  const cacheShort = Math.max(cache5m - cache12h, 0)
  // Cached image tokens leave both cr and img when img_cr is priced.
  const imageCache =
    !isClaude && isSeparatelyPriced('img_cr')
      ? Math.min(other.image_cache_tokens || 0, cacheRead)
      : 0
  const promptDeductions: BillingTokenDeduction[] = []
  const completionDeductions: BillingTokenDeduction[] = []

  let p = log.prompt_tokens
  let c = log.completion_tokens
  if (!isClaude) {
    // GPT-style totals include cache + media; subtract whatever is
    // separately priced in the formula below.
    const deductPrompt = (varName: string, tokens: number) => {
      if (!isSeparatelyPriced(varName) || tokens <= 0) return
      p -= tokens
      promptDeductions.push({ varName, tokens })
    }
    const deductCompletion = (varName: string, tokens: number) => {
      if (!isSeparatelyPriced(varName) || tokens <= 0) return
      c -= tokens
      completionDeductions.push({ varName, tokens })
    }
    deductPrompt('cr', cacheRead - imageCache)
    deductPrompt('cc', cacheShort)
    deductPrompt('cc1h', cache1h)
    deductPrompt('cc12h', cache12h)
    deductPrompt('img', imageTokens.input - imageCache)
    deductPrompt('img_cr', imageCache)
    deductPrompt('ai', audioIn)
    deductCompletion('img_o', imageTokens.output)
    deductCompletion('ao', audioOut)
    p = Math.max(0, p)
    c = Math.max(0, c)
  }

  const tokenNormalizations: BillingTokenNormalization[] = []
  if (promptDeductions.length > 0) {
    tokenNormalizations.push({
      varName: 'p',
      rawTokens: log.prompt_tokens,
      deductions: promptDeductions,
      normalizedTokens: p,
    })
  }
  if (completionDeductions.length > 0) {
    tokenNormalizations.push({
      varName: 'c',
      rawTokens: log.completion_tokens,
      deductions: completionDeductions,
      normalizedTokens: c,
    })
  }

  return {
    tokensByVar: {
      p,
      c,
      cr: cacheRead - imageCache,
      cc: cacheShort,
      cc1h: cache1h,
      cc12h: cache12h,
      img: imageTokens.input - imageCache,
      img_cr: imageCache,
      img_o: imageTokens.output,
      ai: audioIn,
      ao: audioOut,
    },
    tokenNormalizations,
  }
}

/**
 * Per-variable unit prices in USD per 1M tokens.
 *
 * tiered_expr path reads the prices directly from the matched ParsedTier;
 * standard ModelRatio path reconstructs them from `model_ratio × 2` and
 * the per-category sub-ratios — exact same formula as BillingBreakdown
 * uses to render the `$X/M` rows.
 */
function extractPricesByVar(other: LogOtherData): Record<string, number> {
  const isExpressionBilling =
    other.billing_mode === 'tiered_expr' || other.billing_mode === 'flat_price'

  if (isExpressionBilling) {
    const summary = getTieredBillingSummary(other)
    if (!summary) return {}
    // priceEntries is keyed by ParsedTier.field name (inputPrice,
    // outputPrice, …); look up the matching expression-variable key via
    // BILLING_PRICING_VARS.
    const fieldToKey: Record<string, string> = {}
    for (const v of BILLING_PRICING_VARS) {
      if (v.field) fieldToKey[v.field] = v.key
    }
    const out: Record<string, number> = {}
    for (const entry of summary.priceEntries) {
      const key = fieldToKey[entry.field]
      if (key) out[key] = entry.price
    }
    return out
  }

  if (other.model_ratio == null) return {}
  const baseInputUSD = other.model_ratio * 2.0

  // Mirrors the rendering rules at details-dialog.tsx:198-282 so the
  // formula's terms match what the user already sees in the unit-price
  // rows above it.
  const out: Record<string, number> = {
    p: baseInputUSD,
  }
  if (other.completion_ratio != null) {
    out.c = baseInputUSD * other.completion_ratio
  }
  // Cache prices only when ratio !== 1 (matches BillingBreakdown gating).
  if (other.cache_ratio != null && other.cache_ratio !== 1) {
    out.cr = baseInputUSD * other.cache_ratio
  }
  if (
    other.cache_creation_ratio_5m != null &&
    other.cache_creation_ratio_5m !== 0
  ) {
    out.cc = baseInputUSD * other.cache_creation_ratio_5m
  } else if (
    other.cache_creation_ratio != null &&
    other.cache_creation_ratio !== 1
  ) {
    out.cc = baseInputUSD * other.cache_creation_ratio
  }
  if (
    other.cache_creation_ratio_1h != null &&
    other.cache_creation_ratio_1h !== 0
  ) {
    out.cc1h = baseInputUSD * other.cache_creation_ratio_1h
  }
  if (other.audio_ratio != null && other.audio_ratio !== 1) {
    out.ai = baseInputUSD * other.audio_ratio
  }
  if (
    other.audio_completion_ratio != null &&
    other.audio_completion_ratio !== 1
  ) {
    out.ao = baseInputUSD * other.audio_completion_ratio
  }
  if (other.image_ratio != null && other.image_ratio !== 1) {
    out.img = baseInputUSD * other.image_ratio
  }
  return out
}

/**
 * Build a structured cost breakdown for the log entry. Returns null for
 * paths where the additive formula does not apply (per-call, audio_seconds,
 * duration_seconds) or when the billing data is incomplete.
 */
export function buildBillingFormula(
  log: UsageLog,
  other: LogOtherData
): BillingFormula | null {
  const billingMode = other.billing_mode
  const isExpressionBilling =
    billingMode === 'tiered_expr' || billingMode === 'flat_price'

  // Skip non-additive billing modes: per-call / audio_seconds /
  // duration_seconds all bypass the (Σ tokens × price) shape.
  if (billingMode === 'audio_seconds' || billingMode === 'duration_seconds') {
    return null
  }
  if (!isExpressionBilling && (other.model_price ?? 0) > 0) {
    return null
  }
  if (!isExpressionBilling && other.model_ratio == null) {
    return null
  }

  const pricesByVar = extractPricesByVar(other)

  if (Object.keys(pricesByVar).length === 0) return null

  const { tokensByVar, tokenNormalizations } = extractTokensByVar(
    log,
    other,
    pricesByVar
  )

  // Keep historical formulas identical to the backend's legacy export.
  let cacheMode = isExpressionBilling
    ? getTierCachePricingMode(getTieredBillingSummary(other)?.tiers ?? [], log.model_name)
    : getCachePricingMode(Object.keys(pricesByVar), log.model_name)
  if (
    cacheMode === 'gpt' &&
    !pricesByVar.cc12h &&
    (other.cache_creation_tokens_12h || 0) > 0
  ) {
    cacheMode = 'custom'
  }

  const terms: BillingFormulaTerm[] = []
  // Iterate in BILLING_PRICING_VARS order so display order is stable
  // (input, output, cache read, standard cache write, cache write 1h, …).
  for (const v of BILLING_PRICING_VARS) {
    const key = v.key
    const tokens = tokensByVar[key] ?? 0
    const price = pricesByVar[key] ?? 0
    if (tokens <= 0 || price <= 0) continue
    terms.push({
      varName: key,
      varLabel: getCachePriceLabels(v, cacheMode).shortLabel,
      tokens,
      pricePerMillionUSD: price,
      productUSD: (tokens * price) / 1_000_000,
    })
  }

  if (terms.length === 0) return null

  const subtotalUSD = terms.reduce((sum, term) => sum + term.productUSD, 0)

  const userGR = other.user_group_ratio
  const isUserExclusive =
    userGR != null && Number.isFinite(userGR) && userGR !== -1
  const effectiveGR = isUserExclusive ? userGR : other.group_ratio
  const groupRatio =
    effectiveGR != null && Number.isFinite(effectiveGR) ? effectiveGR : null
  // The backend applies time-based request rules inside the expression, so
  // re-evaluate them at the log's creation time to match the charged quota.
  let timeMultiplier: number | null = null
  if (isExpressionBilling && log.created_at > 0) {
    const multiplier = getTimePricingSummary(
      decodeBillingExprB64(other.expr_b64),
      new Date(log.created_at * 1000)
    )?.currentMultiplier
    if (multiplier != null && Number.isFinite(multiplier) && multiplier !== 1) {
      timeMultiplier = multiplier
    }
  }
  const totalUSD = subtotalUSD * (timeMultiplier ?? 1) * (groupRatio ?? 1)

  return {
    terms,
    tokenNormalizations,
    subtotalUSD,
    timeMultiplier,
    groupRatio,
    groupRatioIsUserExclusive: isUserExclusive,
    totalUSD,
    cacheHitRate: computeCacheHitRate(log, other),
  }
}

/**
 * Cache hit rate: cr / (p + cr + cc), excludes cc1h per user spec.
 * Only depends on the token counts in the log, so it is independent of which
 * rows are separately priced and of whether the billing process was recorded
 * at settlement or rebuilt.
 */
export function computeCacheHitRate(
  log: UsageLog,
  other: LogOtherData
): number | null {
  const crTokens = other.cache_tokens || 0
  const ccTokens = getCacheCreation5mTokens(other)
  const cc1hTokens = other.cache_creation_tokens_1h || 0
  const audioInputTokens = other.audio_input || 0
  const promptTokens = log.prompt_tokens || 0
  const pTokens =
    other.claude === true
      ? promptTokens
      : Math.max(
          0,
          promptTokens - crTokens - ccTokens - cc1hTokens - audioInputTokens
        )
  const cacheDenom = pTokens + crTokens + ccTokens
  return cacheDenom > 0 && crTokens > 0 ? crTokens / cacheDenom : null
}

// Only normalize labels for display, never rewrite recorded billing items.
export function billingItemLabel(label: string): string {
  switch (label) {
    case 'Cache Write (30m)':
    case 'Cache Write (5m)':
      return 'Cache Write (5m/30m)'
    case 'Cache Write (Claude 1h)':
      return 'Cache Write (1h)'
    case 'Cache Write (GPT 12h)':
      return 'Cache Write (12h)'
    default:
      return label
  }
}

/**
 * eflow: 结算时写入的计费明细。新日志的「计费过程」优先读它（数据直接来自后端计费代码），
 * 没有或版本不认识时返回 null，回退到上面 buildBillingFormula 的事后重建。
 */
export function getBillingBreakdown(
  other: LogOtherData | null | undefined
): BillingBreakdown | null {
  const breakdown = other?.billing_breakdown
  if (!breakdown || breakdown.v !== 1 || !Array.isArray(breakdown.items)) {
    return null
  }
  return breakdown
}

/** 计费明细里各单位的单价分母文本，例如 `/M`、`/1K`。 */
export function getBreakdownPerLabel(per: number): string {
  if (per === 1_000_000) return '/M'
  if (per === 1000) return '/1K'
  return ''
}

/**
 * eflow: 把旧日志事后重建的 BillingFormula 转成与结算明细相同的结构，
 * 新旧日志的「计费过程」用同一个组件展示。
 */
export function formulaToBreakdown(formula: BillingFormula): BillingBreakdown {
  return {
    v: 1,
    mode: 'reconstructed',
    normalizations: formula.tokenNormalizations.map((n) => ({
      varName: n.varName,
      rawTokens: n.rawTokens,
      deductions: n.deductions.map((d) => ({
        varName: d.varName,
        tokens: d.tokens,
      })),
      normalizedTokens: n.normalizedTokens,
    })),
    items: formula.terms.map((term) => ({
      key: term.varName,
      label: term.varLabel,
      qty: term.tokens,
      unit: 'tokens',
      price: term.pricePerMillionUSD,
      per: 1_000_000,
      amount: term.productUSD,
    })),
    subtotal: formula.subtotalUSD,
    multipliers:
      formula.timeMultiplier !== null
        ? [
            {
              key: 'time',
              label: 'Time-based pricing',
              value: formula.timeMultiplier,
            },
          ]
        : [],
    group_ratio: formula.groupRatio ?? 1,
    user_group_ratio: formula.groupRatioIsUserExclusive,
    total: formula.totalUSD,
    quota_per_unit: 0,
    quota: 0,
  }
}

export interface BillingProcess {
  breakdown: BillingBreakdown
  /** recorded：结算时写入；reconstructed：旧日志按当时记录的字段重建。 */
  source: 'recorded' | 'reconstructed'
  cacheHitRate: number | null
}

/**
 * eflow: 日志的计费过程。优先读结算时写入的 billing_breakdown；旧日志没有时
 * 用 buildBillingFormula 按日志里当时存下的倍率、价格与 token 数重建（不读当前价格）。
 * 与后端导出（pkg/billingbreakdown）用同一份夹具 billing-formula-cases.json 校验。
 */
export function resolveBillingProcess(
  log: UsageLog,
  other: LogOtherData | null
): BillingProcess | null {
  const recorded = getBillingBreakdown(other)
  if (recorded && other) {
    return {
      breakdown: recorded,
      source: 'recorded',
      cacheHitRate: computeCacheHitRate(log, other),
    }
  }
  if (!other) return null
  const formula = buildBillingFormula(log, other)
  if (!formula) return null
  return {
    breakdown: formulaToBreakdown(formula),
    source: 'reconstructed',
    cacheHitRate: formula.cacheHitRate,
  }
}
