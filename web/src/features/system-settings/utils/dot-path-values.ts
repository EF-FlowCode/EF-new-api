import type { FieldValues } from 'react-hook-form'

// eflow: 设置项的 key 带点号（如 grok.violation_deduction_enabled）。react-hook-form
// 把带点号的字段名当成路径，写入时生成嵌套对象，所以表单默认值和 zod schema 都要用
// 嵌套结构，提交时再展平回后端的 key。schema 写成扁平 key 时校验读到的永远是旧值或
// undefined，表现为保存不了。

export function isPlainObject(
  value: unknown
): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

function setDeepValue(
  target: Record<string, unknown>,
  path: string,
  value: unknown
) {
  const segments = path.split('.')
  let current: Record<string, unknown> = target

  segments.forEach((segment, index) => {
    const isLast = index === segments.length - 1
    if (isLast) {
      current[segment] = value
      return
    }

    const next = current[segment]
    if (isPlainObject(next)) {
      current = next as Record<string, unknown>
      return
    }

    current[segment] = {}
    current = current[segment] as Record<string, unknown>
  })
}

/** 把 { 'a.b': 1 } 展开成 { a: { b: 1 } }；已经是嵌套结构的原样保留。 */
export function expandDotPaths<T extends FieldValues>(
  values: T | undefined
): T | undefined {
  if (!values || !isPlainObject(values)) {
    return values
  }

  const result: Record<string, unknown> = {}

  Object.entries(values).forEach(([key, value]) => {
    if (key.includes('.')) {
      setDeepValue(result, key, value)
      return
    }

    if (isPlainObject(value)) {
      result[key] = expandDotPaths(value as FieldValues)
      return
    }

    result[key] = value
  })

  return result as T
}

/** 把 { a: { b: 1 } } 展平成 { 'a.b': 1 }；数组当作一个值，不再展开。 */
export function flattenValues<T extends FieldValues>(
  values: T,
  parentKey?: string,
  result: Record<string, unknown> = {}
): Record<string, unknown> {
  if (!isPlainObject(values)) {
    if (typeof parentKey === 'string') {
      result[parentKey] = values
    }
    return result
  }

  Object.entries(values).forEach(([key, value]) => {
    const nextKey = parentKey ? `${parentKey}.${key}` : key

    if (isPlainObject(value)) {
      flattenValues(value as FieldValues, nextKey, result)
      return
    }

    result[nextKey] = value
  })

  return result
}

export type ChangedOption = { key: string; value: string | number | boolean }

/**
 * 把（嵌套的）表单值展平，挑出与初始值不同的设置项。defaults 用后端的扁平 key；
 * 只比较 defaults 里有的 key，表单里没有值（undefined / null）的不提交。
 */
export function changedOptionEntries(
  values: FieldValues,
  defaults: Record<string, unknown>
): ChangedOption[] {
  const flattened = flattenValues(values)
  return Object.keys(defaults).flatMap((key) => {
    const value = flattened[key]
    if (value === undefined || value === null || value === defaults[key]) {
      return []
    }
    return [{ key, value: value as string | number | boolean }]
  })
}
