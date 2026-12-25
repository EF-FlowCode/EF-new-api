import { useMemo } from 'react'

export type ModelMappingGuardrail = {
  invalidJson: boolean
  entries: Array<{ source: string; target: string }>
  missingSourceModels: string[]
  exposedTargetModels: string[]
}

const EMPTY_GUARDRAIL: ModelMappingGuardrail = {
  invalidJson: false,
  entries: [],
  missingSourceModels: [],
  exposedTargetModels: [],
}

/**
 * Hints shown next to the model list and the mapping editor: mapping sources
 * missing from Models, and upstream targets that Models also exposes.
 */
export function computeModelMappingGuardrail(
  modelMapping: string | undefined,
  models: string[]
): ModelMappingGuardrail {
  if (!modelMapping?.trim()) return EMPTY_GUARDRAIL

  try {
    const parsed = JSON.parse(modelMapping)
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
      return { ...EMPTY_GUARDRAIL, invalidJson: true }
    }

    const entries = Object.entries(parsed).reduce<
      Array<{ source: string; target: string }>
    >((acc, [rawSource, rawTarget]) => {
      const source = String(rawSource).trim()
      const target = String(rawTarget ?? '').trim()
      if (source && target) acc.push({ source, target })
      return acc
    }, [])

    const missingSourceModels = Array.from(
      new Set(
        entries
          .filter((entry) => !models.includes(entry.source))
          .map((entry) => entry.source)
      )
    )
    const exposedTargetModels = Array.from(
      new Set(
        entries
          .filter((entry) => models.includes(entry.target))
          .map((entry) => entry.target)
      )
    )
    return {
      invalidJson: false,
      entries,
      missingSourceModels,
      exposedTargetModels,
    }
  } catch {
    return { ...EMPTY_GUARDRAIL, invalidJson: true }
  }
}

export function useModelMappingGuardrail(
  modelMapping: string | undefined,
  models: string[]
): ModelMappingGuardrail {
  return useMemo(
    () => computeModelMappingGuardrail(modelMapping, models),
    [modelMapping, models]
  )
}

export const formatModelNames = (models: string[]): string =>
  models.map((model) => `"${model}"`).join(', ')
