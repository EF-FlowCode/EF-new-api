/*
 * eflow: keeping the model list in step with model redirects (upstream's
 * in-drawer syncModelsWithMapping / getModelMappingSyncBaseline, 0cde9d94f and
 * be5e3153d, extracted as pure functions).
 *
 * A complete pair publishes its request name in the model list and hides the
 * raw upstream name; removing the pair reverses that. The baseline remembers
 * which aliases were published and which targets were hidden by the sync, so
 * only the sync's own changes are undone. Mappings already reflected in the
 * model list when a channel is loaded count as synced.
 */
import { parseModelsString } from './model-mapping-validation'

export type ModelMappingSyncBaseline = {
  /** Request names the sync treats as published by it. */
  aliases: string[]
  /** Upstream names the sync treats as hidden by it. */
  targets: string[]
}

export const EMPTY_MODEL_MAPPING_SYNC_BASELINE: ModelMappingSyncBaseline = {
  aliases: [],
  targets: [],
}

/** Complete `from → to` pairs of a mapping, or null when it is not an object. */
function parseMappingPairs(mapping: string): Array<[string, string]> | null {
  let parsed: unknown
  try {
    parsed = JSON.parse(mapping.trim() || '{}')
  } catch {
    return null
  }
  if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
    return null
  }
  const pairs: Array<[string, string]> = []
  for (const [rawFrom, rawTo] of Object.entries(parsed)) {
    if (typeof rawTo !== 'string') continue
    const from = rawFrom.trim()
    const to = rawTo.trim()
    if (from && to) pairs.push([from, to])
  }
  return pairs
}

function toModelList(models: readonly string[] | string): string[] {
  return typeof models === 'string' ? parseModelsString(models) : [...models]
}

/**
 * The baseline for a mapping and model list as they are: aliases already in
 * the list count as published, targets already missing count as hidden.
 */
export function getModelMappingSyncBaseline(
  mapping: string,
  models: readonly string[] | string
): ModelMappingSyncBaseline {
  const pairs = parseMappingPairs(mapping)
  if (!pairs) return { aliases: [], targets: [] }
  const modelSet = new Set(toModelList(models))
  const aliases = new Set<string>()
  const targets = new Set<string>()
  for (const [from, to] of pairs) {
    if (modelSet.has(from)) aliases.add(from)
    if (!modelSet.has(to)) targets.add(to)
  }
  return { aliases: [...aliases], targets: [...targets] }
}

/**
 * Applies `mapping` to the model list relative to `baseline`. Returns null
 * (nothing to do) when the mapping is not a valid object.
 */
export function syncModelsWithMapping(
  models: readonly string[] | string,
  mapping: string,
  baseline: ModelMappingSyncBaseline
): { models: string[]; baseline: ModelMappingSyncBaseline } | null {
  const pairs = parseMappingPairs(mapping)
  if (!pairs) return null
  const aliasSet = new Set(pairs.map(([from]) => from))
  const targetSet = new Set(pairs.map(([, to]) => to))
  const syncedAliases = new Set(baseline.aliases)
  let next = toModelList(models).filter(
    (model) => !(syncedAliases.has(model) && !aliasSet.has(model))
  )
  for (const target of baseline.targets) {
    if (!targetSet.has(target) && !next.includes(target)) next.push(target)
  }
  next = next.filter((model) => !targetSet.has(model))
  for (const alias of aliasSet) {
    if (!next.includes(alias)) next.push(alias)
  }
  return {
    models: next,
    baseline: { aliases: [...aliasSet], targets: [...targetSet] },
  }
}
