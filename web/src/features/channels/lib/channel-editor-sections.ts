import { BASE_URL_REQUIRED_TYPES, CHANNEL_TYPE_OLLAMA } from '../constants'
import {
  HTTP_PROTOCOL_HTTP1,
  OTHER_REQUIRED_TYPES,
  type ChannelFormValues,
} from './channel-form'

/**
 * eflow: the channel editor's tabs (docs/research/new-api-upstream-2026-12/
 * I-channel-editor-merge.md §3.2). Every form field belongs to exactly one tab;
 * tab status and the jump to the first invalid field both read this table.
 */
export type ChannelEditorSection =
  | 'connection'
  | 'routing'
  | 'request'
  | 'other'

export const CHANNEL_EDITOR_SECTIONS: readonly ChannelEditorSection[] = [
  'connection',
  'routing',
  'request',
  'other',
]

/** Field → tab, listed in on-screen order within each tab. */
export const CHANNEL_FORM_FIELD_SECTION: Record<
  keyof ChannelFormValues,
  ChannelEditorSection
> = {
  // Connection & Models: basic, connection, authentication, models, groups
  name: 'connection',
  type: 'connection',
  status: 'connection',
  openai_organization: 'connection',
  base_url: 'connection',
  other: 'connection',
  azure_responses_version: 'connection',
  is_enterprise_account: 'connection',
  aws_key_type: 'connection',
  aws_api_type: 'connection',
  vertex_key_type: 'connection',
  vertex_api_version: 'connection',
  vertex_project_id: 'connection',
  multi_key_mode: 'connection',
  key: 'connection',
  key_mode: 'connection',
  multi_key_type: 'connection',
  batch_add_set_key_prefix_2_name: 'connection',
  models: 'connection',
  group: 'connection',
  // Routing & Mapping: channel routing, model mapping, routing strategy,
  // resilience
  channel_routing: 'routing',
  model_mapping: 'routing',
  priority: 'routing',
  weight: 'routing',
  test_model: 'routing',
  auto_ban: 'routing',
  rate_limit: 'routing',
  risk_control_headers: 'routing',
  error_filter_rules: 'routing',
  // Request & Response: override rules, request processing, field passthrough
  status_code_mapping: 'request',
  param_override: 'request',
  header_override: 'request',
  force_format: 'request',
  ollama_openai_chat: 'request',
  thinking_to_content: 'request',
  pass_through_body_enabled: 'request',
  no_charge_empty_failure: 'request',
  strict_stream_terminal: 'request',
  system_prompt: 'request',
  system_prompt_override: 'request',
  allow_service_tier: 'request',
  disable_store: 'request',
  allow_safety_identifier: 'request',
  allow_include_obfuscation: 'request',
  allow_inference_geo: 'request',
  allow_speed: 'request',
  claude_beta_query: 'request',
  // Other: connection extras, upstream model detection, price sync, notes
  proxy: 'other',
  http_protocol: 'other',
  http2_connection_shards: 'other',
  upstream_model_update_check_enabled: 'other',
  upstream_model_update_auto_sync_enabled: 'other',
  upstream_model_update_ignored_models: 'other',
  ratio_sync_access_token: 'other',
  ratio_sync_user_id: 'other',
  content_host: 'other',
  content_connections: 'other',
  tag: 'other',
  remark: 'other',
  // Raw JSON carriers, never edited directly
  setting: 'other',
  settings: 'other',
}

export function sectionOfField(field: string): ChannelEditorSection {
  return (
    CHANNEL_FORM_FIELD_SECTION[field as keyof ChannelFormValues] ?? 'connection'
  )
}

/** The first invalid field in tab order, then on-screen order within the tab. */
export function firstInvalidField(
  errors: Partial<Record<string, unknown>>
): keyof ChannelFormValues | undefined {
  const fields = Object.keys(CHANNEL_FORM_FIELD_SECTION) as Array<
    keyof ChannelFormValues
  >
  for (const section of CHANNEL_EDITOR_SECTIONS) {
    const field = fields.find(
      (name) => CHANNEL_FORM_FIELD_SECTION[name] === section && errors[name]
    )
    if (field) return field
  }
  return undefined
}

export type ChannelEditorSectionState =
  | 'error'
  | 'incomplete'
  | 'configured'
  | 'default'

export type ChannelEditorSectionStatus = {
  state: ChannelEditorSectionState
  errorCount: number
}

function isConfigured(
  section: ChannelEditorSection,
  values: ChannelFormValues
): boolean {
  switch (section) {
    case 'connection':
      return true
    case 'routing':
      return Boolean(
        values.channel_routing?.trim() ||
        values.model_mapping?.trim() ||
        values.priority ||
        values.weight ||
        values.test_model?.trim() ||
        values.auto_ban === 0 ||
        values.rate_limit?.enabled ||
        values.risk_control_headers?.length ||
        values.error_filter_rules?.length
      )
    case 'request':
      return Boolean(
        values.status_code_mapping?.trim() ||
        values.param_override?.trim() ||
        values.header_override?.trim() ||
        values.force_format ||
        values.thinking_to_content ||
        values.pass_through_body_enabled ||
        values.no_charge_empty_failure ||
        values.strict_stream_terminal ||
        (values.type === CHANNEL_TYPE_OLLAMA && values.ollama_openai_chat) ||
        values.system_prompt?.trim() ||
        values.system_prompt_override ||
        values.allow_service_tier ||
        values.disable_store ||
        values.allow_safety_identifier ||
        values.allow_include_obfuscation ||
        values.allow_inference_geo ||
        values.allow_speed ||
        values.claude_beta_query
      )
    case 'other':
      return Boolean(
        values.proxy?.trim() ||
        values.http_protocol === HTTP_PROTOCOL_HTTP1 ||
        (values.http2_connection_shards ?? 1) > 1 ||
        values.upstream_model_update_check_enabled ||
        values.upstream_model_update_auto_sync_enabled ||
        values.upstream_model_update_ignored_models?.trim() ||
        values.ratio_sync_access_token?.trim() ||
        values.ratio_sync_user_id ||
        values.content_host?.trim() ||
        values.content_connections ||
        values.tag?.trim() ||
        values.remark?.trim()
      )
  }
}

/** Required inputs of the Connection & Models tab that are still empty. */
function isConnectionIncomplete(
  values: ChannelFormValues,
  isEditing: boolean
): boolean {
  return (
    !values.name?.trim() ||
    !values.models?.trim() ||
    !values.group?.length ||
    (!isEditing && !values.key?.trim()) ||
    (BASE_URL_REQUIRED_TYPES.has(values.type) && !values.base_url?.trim()) ||
    (OTHER_REQUIRED_TYPES.has(values.type) && !values.other?.trim())
  )
}

export function getChannelEditorSectionStatus(
  values: ChannelFormValues,
  errors: Partial<Record<string, unknown>>,
  isEditing: boolean
): Record<ChannelEditorSection, ChannelEditorSectionStatus> {
  const counts: Record<ChannelEditorSection, number> = {
    connection: 0,
    routing: 0,
    request: 0,
    other: 0,
  }
  for (const field of Object.keys(errors)) {
    if (errors[field]) counts[sectionOfField(field)] += 1
  }
  const status = {} as Record<ChannelEditorSection, ChannelEditorSectionStatus>
  for (const section of CHANNEL_EDITOR_SECTIONS) {
    let state: ChannelEditorSectionState = 'default'
    if (counts[section] > 0) state = 'error'
    else if (section === 'connection') {
      state = isConnectionIncomplete(values, isEditing)
        ? 'incomplete'
        : 'configured'
    } else if (isConfigured(section, values)) state = 'configured'
    status[section] = { state, errorCount: counts[section] }
  }
  return status
}
