/*
 * eflow: alias lookups derived from `model_mapping`, for the redirect hints in
 * the model pickers (upstream 0cde9d94f builds these inside its drawer).
 *
 * - `targetBySource`: request name → upstream name. The models MultiSelect
 *   shows "Redirects to {{model}}" as the option hint of a redirected model.
 * - `aliasByTarget`: upstream name → first request name mapped to it. The
 *   upstream model selection shows it as the alias badge of a fetched model.
 *
 * Pairs follow the guardrail rules: keys and values are trimmed and pairs with
 * an empty side are ignored. Invalid mappings yield empty lookups.
 */

export type ModelMappingAliases = {
  targetBySource: Record<string, string>
  aliasByTarget: Record<string, string>
}

export function getModelMappingAliases(
  mapping: string | undefined
): ModelMappingAliases {
  const empty: ModelMappingAliases = { targetBySource: {}, aliasByTarget: {} }
  if (!mapping?.trim()) return empty
  let parsed: unknown
  try {
    parsed = JSON.parse(mapping)
  } catch {
    return empty
  }
  if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
    return empty
  }
  // Maps first, then fromEntries: names such as "__proto__" stay plain keys.
  const targetBySource = new Map<string, string>()
  const aliasByTarget = new Map<string, string>()
  for (const [rawSource, rawTarget] of Object.entries(parsed)) {
    if (typeof rawTarget !== 'string') continue
    const source = rawSource.trim()
    const target = rawTarget.trim()
    if (!source || !target) continue
    targetBySource.set(source, target)
    if (!aliasByTarget.has(target)) aliasByTarget.set(target, source)
  }
  return {
    targetBySource: Object.fromEntries(targetBySource),
    aliasByTarget: Object.fromEntries(aliasByTarget),
  }
}

/**
 * Adds a hint to every option whose value is a redirected request name. The
 * caller formats the hint (translation stays with the component).
 */
export function withRedirectHints<T extends { value: string }>(
  options: readonly T[],
  targetBySource: Record<string, string>,
  formatHint: (target: string) => string
): Array<T & { hint?: string }> {
  return options.map((option) => {
    const target = Object.hasOwn(targetBySource, option.value)
      ? targetBySource[option.value]
      : undefined
    return target ? { ...option, hint: formatHint(target) } : { ...option }
  })
}
