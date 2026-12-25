/*
 * eflow: read-only view of task plugin production bindings for the channel
 * editor. GET /api/plugin/task/runtime/production/bindings (Root only) returns
 * service/taskplugin.BindingStatus for every binding; bindings are written by
 * the release tooling, never from the editor.
 */
import { api } from '@/lib/api'

export const TASK_PLUGIN_PRODUCTION_BINDINGS_PATH =
  '/api/plugin/task/runtime/production/bindings'

/** service/taskplugin.BindingStatus */
export type TaskPluginBindingStatus = {
  channel_id: number
  key: string
  version: string
  source_hash: string
  enabled: boolean
  /** Whether the bound hash is in the source store. */
  source_stored: boolean
  /** running / paused / stale / not_applied */
  state: string
  reason?: string
  /** This binary's embedded plugin of the same key, if any. */
  builtin_version?: string
  builtin_source_hash?: string
  /** The embedded plugin differs from the bound one. */
  upgrade_available: boolean
  hint?: string
}

/**
 * Every production binding. Errors are not reported globally: the editor just
 * hides the card when the list is unavailable.
 */
export async function getTaskPluginProductionBindings(): Promise<
  TaskPluginBindingStatus[]
> {
  const res = await api.get(TASK_PLUGIN_PRODUCTION_BINDINGS_PATH, {
    skipErrorHandler: true,
    skipBusinessError: true,
  })
  const body = res.data as { success?: boolean; data?: unknown }
  if (!body?.success) throw new Error('production bindings unavailable')
  return Array.isArray(body.data)
    ? (body.data as TaskPluginBindingStatus[])
    : []
}

export function bindingsForChannel(
  bindings: readonly TaskPluginBindingStatus[] | undefined,
  channelId: number | null
): TaskPluginBindingStatus[] {
  if (!bindings || !channelId) return []
  return bindings.filter((binding) => binding.channel_id === channelId)
}

/** The first 12 hex digits, enough to tell sources apart on screen. */
export function shortSourceHash(hash: string | undefined): string {
  return (hash ?? '').replace(/^sha256:/, '').slice(0, 12)
}

export type BindingBuildComparison = 'same' | 'differs' | 'no-builtin'

export function compareWithEmbeddedBuild(
  binding: TaskPluginBindingStatus
): BindingBuildComparison {
  if (!binding.builtin_source_hash) return 'no-builtin'
  return binding.upgrade_available ||
    binding.builtin_source_hash !== binding.source_hash
    ? 'differs'
    : 'same'
}
