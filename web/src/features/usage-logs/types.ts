/**
 * Type definitions for usage logs
 */
import type { UsageLog } from './data/schema'

// ============================================================================
// Log Category Types
// ============================================================================

/**
 * Log category for different log types
 */
export type LogCategory = 'common' | 'drawing' | 'task'

// ============================================================================
// Filter Types
// ============================================================================

/**
 * Common filters (shared across all log types)
 */
export interface CommonFilters {
  startTime?: Date
  endTime?: Date
  channel?: string
}

/**
 * Common logs specific filters
 */
export interface CommonLogFilters extends CommonFilters {
  model?: string
  token?: string
  group?: string
  username?: string
  userId?: string
  requestId?: string
}

/**
 * Drawing logs specific filters
 */
export interface DrawingLogFilters extends CommonFilters {
  mjId?: string
}

/**
 * Task logs specific filters
 */
export interface TaskLogFilters extends CommonFilters {
  taskId?: string
}

/**
 * Union type for all log filters
 */
export type LogFilters = CommonLogFilters | DrawingLogFilters | TaskLogFilters

// ============================================================================
// Common Logs Additional Types
// ============================================================================

/**
 * Parsed data from the 'other' field in usage logs
 */
export interface ChannelAffinityInfo {
  rule_name?: string
  selected_group?: string
  key_source?: string
  key_path?: string
  key_key?: string
  key_hint?: string
  key_fp?: string
  using_group?: string
}

export interface LogOtherData {
  admin_info?: {
    reject_reason?: string
    is_multi_key?: boolean
    multi_key_index?: number
    use_channel?: number[]
    // eflow: protocol routing attempts, in order
    protocol_attempts?: {
      channel_id: number
      mode: string
      status: number
      fallback_reason?: string
    }[]
    local_count_tokens?: boolean
    channel_affinity?: ChannelAffinityInfo
    // Top-up audit fields (type=1, admin only)
    payment_method?: string
    callback_payment_method?: string
    caller_ip?: string
    server_ip?: string
    version?: string
    node_name?: string
    // Manage audit fields (type=3, admin only)
    admin_username?: string
    admin_id?: number | string
  }
  request_path?: string
  // Structured log content (upstream #7712): English source keys plus params,
  // rendered in the viewer's language. `content` keeps the stored text for
  // exports and older rows.
  content_parts?: {
    key: string
    params?: Record<string, string | number | boolean>
  }[]
  request_conversion?: string[]
  ws?: boolean
  audio?: boolean
  audio_input?: number
  audio_output?: number
  text_input?: number
  text_output?: number
  cache_tokens?: number
  cache_creation_tokens?: number
  cache_creation_tokens_5m?: number
  cache_creation_tokens_1h?: number
  cache_creation_tokens_12h?: number
  image_cache_tokens?: number
  claude?: boolean
  model_ratio?: number
  completion_ratio?: number
  model_price?: number
  group_ratio?: number
  user_group_ratio?: number
  cache_ratio?: number
  cache_creation_ratio?: number
  cache_creation_ratio_5m?: number
  cache_creation_ratio_1h?: number
  is_model_mapped?: boolean
  upstream_model_name?: string
  // 诊断用：上游声明的响应模型。是否不一致不存标志位，由 isResponseModelMismatch
  // 按名称现算，历史日志也按当前规则判断。
  response_model?: {
    requested_model: string
    upstream_model: string
    returned_model: string
  }
  audio_ratio?: number
  audio_completion_ratio?: number
  frt?: number
  // Tiered (expression-based) billing fields, set by backend when
  // billing_mode === 'tiered_expr'. expr_b64 is the base64-encoded billing
  // expression and matched_tier is the label of the tier that fired.
  billing_mode?: string
  expr_b64?: string
  matched_tier?: string
  input_tokens?: number
  input_price?: number
  // eflow: 按时长计费的实际计费秒数。视频任务(billing_mode=
  // duration_seconds)由后端写入；ASR(billing_mode=audio_seconds)秒数即
  // prompt_tokens(秒当 token)，不写本字段。
  dur_sec?: number
  reasoning_effort?: string
  image?: boolean
  image_ratio?: number
  image_input?: number
  // Legacy logs used image_output for input image tokens. New logs include
  // image_input (even when zero), making image_output unambiguously output-side.
  image_output?: number
  web_search?: boolean
  web_search_call_count?: number
  web_search_price?: number
  file_search?: boolean
  file_search_call_count?: number
  file_search_price?: number
  audio_input_seperate_price?: boolean
  audio_input_token_count?: number
  audio_input_price?: number
  image_generation_call?: boolean
  image_generation_call_price?: number
  is_system_prompt_overwritten?: boolean
  po?: string[]
  billing_source?: string
  group?: string
  stream_status?: {
    status?: string
    end_reason?: string
    error_count?: number
    end_error?: string
    errors?: string[]
  }
  // Violation fee fields
  violation_fee?: boolean
  violation_fee_code?: string
  violation_fee_marker?: string
  fee_quota?: number
  // Reject / intercept reason (admin)
  reject_reason?: string
  // Task-related fields (for refund logs, type=6)
  usage_refund_batch_id?: string
  refund_count?: number
  is_task?: boolean
  task_id?: string
  reason?: string
  // eflow: 结算时写入的计费明细（新日志才有），计费过程优先读它，见 lib/format.ts getBillingBreakdown。
  billing_breakdown?: BillingBreakdown
}

/**
 * eflow: 结算时由后端计费代码写入的计费明细（pkg/billingbreakdown.Breakdown）。
 * 金额单位为元（站内 1 元 = 1 美元），合计 = ((Σ items × Π multipliers) + Σ extras)
 * × group_ratio（group_included 时不再乘）× Π post。
 */
export interface BillingBreakdownItem {
  key: string
  label: string
  qty: number
  unit: 'tokens' | 'calls' | 'seconds' | 'quota'
  price: number
  per: number
  ratio?: number
  amount: number
}

export interface BillingBreakdownFactor {
  key: string
  label: string
  value: number
}

export interface BillingBreakdown {
  v: number
  mode: string
  tier?: string
  model_ratio?: number
  model_price?: number
  normalizations?: {
    varName: string
    rawTokens: number
    deductions: { varName: string; tokens: number }[]
    normalizedTokens: number
  }[]
  items: BillingBreakdownItem[]
  subtotal: number
  multipliers?: BillingBreakdownFactor[]
  extras?: BillingBreakdownItem[]
  group_ratio: number
  user_group_ratio?: boolean
  group_included?: boolean
  post?: BillingBreakdownFactor[]
  total: number
  quota_per_unit: number
  quota: number
  adjust?: string
  flags?: string[]
  pre_quota?: number
  actual_quota?: number
  session?: { fp: string; source?: string }
}

/**
 * Log statistics data
 */
export interface LogStatistics {
  quota: number
  rpm: number
  tpm: number
}

// ============================================================================
// Drawing Logs (Midjourney) Types
// ============================================================================

export interface MidjourneyLog {
  id: number
  user_id: number
  channel_id: number
  code: number
  mj_id: string
  action: string // IMAGINE, UPSCALE, VARIATION, etc. (backend field name)
  submit_time: number // milliseconds
  finish_time?: number // milliseconds
  start_time?: number // milliseconds
  fail_reason?: string
  progress: string
  prompt: string
  prompt_en?: string
  description?: string
  buttons?: string
  properties?: string
  image_url?: string
  status: string // NOT_START, SUBMITTED, IN_PROGRESS, SUCCESS, FAILURE, MODAL
  other?: string
  created_at?: number
  updated_at?: number
}

// ============================================================================
// Task Logs Types
// ============================================================================

export interface TaskLog {
  id: number
  user_id: number
  username?: string
  platform: string // suno, kling, runway, etc.
  task_id: string
  action: string // MUSIC, LYRICS, GENERATE, TEXT_GENERATE, etc.
  channel_id: number
  submit_time: number // seconds
  finish_time?: number // seconds
  progress?: string
  progress_message_en?: string
  data?: string // JSON string
  fail_reason?: string
  status: string // NOT_START, SUBMITTED, IN_PROGRESS, SUCCESS, FAILURE, QUEUED, UNKNOWN
  channel_status?: 'disabled' // terminal result served after its channel was disabled
  quota?: number // reserved or settled cost (raw quota)
  properties?: { input?: string; origin_model_name?: string } | null
  other?: string
  created_at?: number
  updated_at?: number
}

// ============================================================================
// Common Log Types
// ============================================================================

export interface GetLogsParams {
  p?: number
  page_size?: number
  type?: number
  username?: string
  user_id?: number
  token_name?: string
  model_name?: string
  start_timestamp?: number
  end_timestamp?: number
  channel?: number
  group?: string
  request_id?: string
  // 后端 model.NewLogSortOptions 白名单：
  // id / created_at / quota / use_time / prompt_tokens / completion_tokens
  sort_by?: string
  sort_order?: 'asc' | 'desc'
}

export interface GetLogsResponse {
  success: boolean
  message?: string
  data?: {
    items: UsageLog[] | MidjourneyLog[] | TaskLog[]
    total: number
    page: number
    page_size: number
  }
}

export interface GetLogStatsParams {
  type?: number
  username?: string
  user_id?: number
  token_name?: string
  model_name?: string
  start_timestamp?: number
  end_timestamp?: number
  channel?: number
  group?: string
  request_id?: string
}

export interface GetLogStatsResponse {
  success: boolean
  message?: string
  data?: LogStatistics
}

// ============================================================================
// Drawing Log Types
// ============================================================================

export interface GetMidjourneyLogsParams {
  p?: number
  page_size?: number
  channel_id?: string
  mj_id?: string
  start_timestamp?: number
  end_timestamp?: number
}

// ============================================================================
// Task Log Types
// ============================================================================

export interface GetTaskLogsParams {
  p?: number
  page_size?: number
  channel_id?: string
  task_id?: string
  start_timestamp?: number
  end_timestamp?: number
}

// ============================================================================
// Fetch Logs Configuration
// ============================================================================

/**
 * Configuration for fetching logs by category
 */
export interface FetchLogsConfig {
  logCategory: LogCategory
  isAdmin: boolean
  page: number
  pageSize: number
  searchParams: Record<string, unknown>
  columnFilters: Array<{ id: string; value: unknown }>
  sortBy?: string
  sortOrder?: 'asc' | 'desc'
}
