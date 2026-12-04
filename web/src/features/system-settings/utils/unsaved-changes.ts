import { flattenValues } from './dot-path-values'

// eflow: 系统设置各表单「有没有未保存的修改」的统一判定，以及汇总所有表单状态的登记表。
// 不直接用 react-hook-form 的 isDirty：带点号的设置项默认值是扁平 key，字段注册后表单值
// 里又多出一份嵌套结构，isDirty 会一直为 true；数字输入框把 5 写成 '5' 也会被算成改动。

function isEmptyValue(value: unknown): boolean {
  return (
    value === undefined ||
    value === null ||
    value === '' ||
    (typeof value === 'number' && Number.isNaN(value))
  )
}

function isSameValue(a: unknown, b: unknown): boolean {
  if (Object.is(a, b)) return true

  const aEmpty = isEmptyValue(a)
  const bEmpty = isEmptyValue(b)
  if (aEmpty || bEmpty) return aEmpty && bEmpty

  if (typeof a === 'number' && typeof b === 'string') {
    return b.trim() !== '' && Number(b) === a
  }
  if (typeof a === 'string' && typeof b === 'number') {
    return isSameValue(b, a)
  }

  if (typeof a === 'object' && typeof b === 'object') {
    return JSON.stringify(a) === JSON.stringify(b)
  }

  return false
}

/**
 * 表单当前值与已保存的值是否不同。两边都先展平成后端的点号 key 再逐项比较；
 * 空字符串、null、undefined、NaN 视为同一个「没填」，数字和它的字符串写法视为相同。
 */
export function hasUnsavedChanges(values: unknown, saved: unknown): boolean {
  const current = flattenValues((values ?? {}) as Record<string, unknown>)
  const baseline = flattenValues((saved ?? {}) as Record<string, unknown>)
  const keys = new Set([...Object.keys(current), ...Object.keys(baseline)])

  for (const key of keys) {
    if (!isSameValue(current[key], baseline[key])) return true
  }
  return false
}

/**
 * 表单是否有未保存的修改：当前值既不等于表单默认值（加载到的已保存值），
 * 也不等于最近一次保存成功时提交的值。
 */
export function isDirtyAgainstSaved(
  values: unknown,
  defaults: unknown,
  lastSaved: unknown
): boolean {
  if (!hasUnsavedChanges(values, defaults)) return false
  return lastSaved === undefined || hasUnsavedChanges(values, lastSaved)
}

/**
 * 汇总多个表单的未保存状态：任意一个表单有改动，整体就算有改动。
 * 「有 / 没有」翻转时，以及每次保存成功时通知订阅者。
 */
export function createUnsavedRegistry() {
  const dirtyIds = new Set<string>()
  const listeners = new Set<() => void>()
  let savedCount = 0

  return {
    /**
     * 记一次保存成功。密钥类设置项保存后后端不回传，表单默认值不会变，
     * 保存按钮靠这个计数知道「刚才那次保存成功了」，把当时的表单值当作已保存。
     */
    markSaved() {
      savedCount += 1
      listeners.forEach((listener) => listener())
    },
    savedCount: () => savedCount,
    set(id: string, dirty: boolean) {
      const before = dirtyIds.size > 0
      if (dirty) {
        dirtyIds.add(id)
      } else {
        dirtyIds.delete(id)
      }
      if (dirtyIds.size > 0 !== before) {
        listeners.forEach((listener) => listener())
      }
    },
    hasUnsaved: () => dirtyIds.size > 0,
    subscribe(listener: () => void) {
      listeners.add(listener)
      return () => {
        listeners.delete(listener)
      }
    },
  }
}

export const unsavedRegistry = createUnsavedRegistry()
