/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
// 历史计费公式需与 pkg/billingbreakdown/legacy.go 的标签一致；定价页面直接用 BILLING_VARS。
import {
  BILLING_PRICING_VARS,
  type BillingVar,
  type ParsedTier,
} from '@/features/pricing/lib/billing-expr'

/**
 * generic：只有缓存读取（含 Gemini）；gpt：cc 是 30 分钟写入、cc12h 是 12 小时；
 * claude：cc 是 5 分钟写入、cc1h 是 1 小时；custom：混用或与模型名对不上，
 * cc 只标普通缓存写入，不写时长。
 */
export type CachePricingMode = 'generic' | 'gpt' | 'claude' | 'custom'

/** Mixed or conflicting cache prices fall back to neutral labels. */
export function getCachePricingMode(
  variables: Iterable<string>,
  modelName?: string
): CachePricingMode {
  const used = new Set(variables)
  const claudeWrite = used.has('cc1h')
  const gptWrite = used.has('cc12h')
  const model = modelName?.toLowerCase() ?? ''
  let modelMode: CachePricingMode | undefined
  if (model.includes('claude')) modelMode = 'claude'
  else if (model.includes('gpt')) modelMode = 'gpt'
  else if (model.includes('gemini')) modelMode = 'generic'

  if (claudeWrite && gptWrite) return 'custom'
  if (claudeWrite) {
    return modelMode && modelMode !== 'claude' ? 'custom' : 'claude'
  }
  if (gptWrite) return modelMode && modelMode !== 'gpt' ? 'custom' : 'gpt'
  if (used.has('cc')) {
    return modelMode === 'gpt' || modelMode === 'claude' ? modelMode : 'custom'
  }
  return modelMode ?? 'generic'
}

/**
 * eflow 的 parseTiersFromExpr 对表达式里没出现的变量也填 0，分不出“没配”和
 * “配成 0”，所以这里只把大于 0 的价格算作已用（上游按 typeof number 判断）。
 */
export function getTierCachePricingMode(
  tiers: readonly ParsedTier[],
  modelName?: string
): CachePricingMode {
  const variables = BILLING_PRICING_VARS.filter(
    (variable) =>
      variable.field &&
      tiers.some((tier) => Number(tier[variable.field as string]) > 0)
  ).map((variable) => variable.key)
  return getCachePricingMode(variables, modelName)
}

export function getCachePriceLabels(
  variable: Pick<BillingVar, 'key' | 'label' | 'shortLabel'>,
  mode: CachePricingMode
): Pick<BillingVar, 'label' | 'shortLabel'> {
  if (variable.key === 'cc') {
    if (mode === 'gpt') {
      return {
        label: 'Cache create (30m) price',
        shortLabel: 'Cache Write (30m)',
      }
    }
    if (mode === 'claude') {
      return {
        label: 'Cache create (5m) price',
        shortLabel: 'Cache Write (5m)',
      }
    }
    return { label: 'Standard cache write price', shortLabel: 'Cache Write' }
  }
  if (variable.key === 'cc1h' && mode !== 'claude') {
    return {
      label: 'Claude cache write (1h) price',
      shortLabel: 'Cache Write (Claude 1h)',
    }
  }
  if (variable.key === 'cc12h' && mode !== 'gpt') {
    return {
      label: 'GPT cache write (12h) price',
      shortLabel: 'Cache Write (GPT 12h)',
    }
  }
  return { label: variable.label, shortLabel: variable.shortLabel }
}
