import type { CatalogModel } from '@/lib/model-catalog'
import { resolveModelProvider } from '@/lib/model-provider'

// 渠道分组消费后端统一解析结果，不在浏览器重复推断品牌。
export function getModelCategory(
  modelName: string,
  metadata: Record<string, CatalogModel> = {}
): string {
  return resolveModelProvider(modelName, metadata)?.name ?? 'Other'
}

export function categorizeModels(
  models: readonly string[],
  metadata: Record<string, CatalogModel> = {}
): Record<string, string[]> {
  const categories: Record<string, string[]> = {}

  for (const model of models) {
    const category = getModelCategory(model, metadata)
    categories[category] ??= []
    categories[category].push(model)
  }

  return categories
}
