import type { CatalogModel } from './model-catalog'

export type ModelProvider = { name: string; icon: string; label?: string }

// The server owns model recognition, aliases and field inheritance.
export function resolveModelProvider(
  modelName: string,
  metadata: Record<string, CatalogModel> = {}
): ModelProvider | null {
  const model = metadata[modelName]
  if (!model || (!model.brand && !model.vendor_name)) return null
  return {
    name: model.vendor_name || model.brand || '',
    label: model.brand || model.vendor_name,
    icon: model.icon || '',
  }
}
