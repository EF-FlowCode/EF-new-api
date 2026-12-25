import type { PlaygroundConfig, ParameterEnabled } from './types'

// Message constants
export const MESSAGE_ROLES = {
  USER: 'user',
  ASSISTANT: 'assistant',
  SYSTEM: 'system',
} as const

export const MESSAGE_STATUS = {
  LOADING: 'loading',
  STREAMING: 'streaming',
  COMPLETE: 'complete',
  ERROR: 'error',
} as const

// API endpoints
export const API_ENDPOINTS = {
  CHAT_COMPLETIONS: '/pg/chat/completions',
  USER_MODELS: '/api/user/models',
  USER_GROUPS: '/api/user/self/groups',
} as const

// Default group — uses 'default' as the safe fallback; auto-group is
// only selected when the backend confirms it is available for the user.
export const DEFAULT_GROUP = 'default' as const

// Default configuration
export const DEFAULT_CONFIG: PlaygroundConfig = {
  model: 'gpt-4o',
  group: DEFAULT_GROUP,
  temperature: 0.7,
  top_p: 1,
  max_tokens: 4096,
  frequency_penalty: 0,
  presence_penalty: 0,
  seed: null,
  stream: true,
}

// 采样参数默认全部不发送，用模型自己的默认值（新一代 Claude 等收到 temperature / top_p 会报错，
// top_p=1 和两个惩罚 0 本来也等于模型默认）。用户在“设置”里逐项开启后才随请求发送。
export const DEFAULT_PARAMETER_ENABLED: ParameterEnabled = {
  temperature: false,
  top_p: false,
  max_tokens: false,
  frequency_penalty: false,
  presence_penalty: false,
  seed: false,
}

// Storage keys
export const STORAGE_KEYS = {
  CONFIG: 'playground_config',
  // 单会话时代的消息，仅用于迁移进第一个会话
  MESSAGES: 'playground_messages',
  // 参数开关。2026-12 改为“默认全关”时换了键名，旧键里的开关（多为当年默认开启）一次性作废，
  // 所有人回到全关；旧键在 loadParameterEnabled 里按用户删除。
  PARAMETER_ENABLED: 'playground_parameter_enabled_v2',
  LEGACY_PARAMETER_ENABLED: 'playground_parameter_enabled',
  // 所有会话存在一个键里的旧格式，仅用于迁移到按会话分键
  SESSIONS: 'playground_sessions',
  // 按会话分键：playground_session:<用户 ID>:<会话 ID>
  SESSION: 'playground_session',
  ACTIVE_SESSION: 'playground_active_session',
  SYSTEM_PRESETS: 'playground_system_presets',
} as const

// 本地最多保留的会话数；再新建会话时删除最早的一个并提示
export const MAX_SESSIONS = 50

// 会话标题未派生前的占位（展示时翻译）
export const DEFAULT_SESSION_TITLE = 'New Chat'

// 附件：单个文件上限（图片、PDF 以 data URL 随请求发送）
export const MAX_ATTACHMENT_FILE_SIZE = 20 * 1024 * 1024
export const MAX_ATTACHMENT_FILES = 10
// 提取出的文字单个文件上限，超出截断，避免撑爆上下文
export const MAX_ATTACHMENT_TEXT_CHARS = 100_000

// Error messages
export const ERROR_MESSAGES = {
  API_REQUEST_ERROR: 'Request error occurred',
  NETWORK_ERROR: 'Network connection failed or server not responding',
  PARSE_ERROR: 'Error parsing response data',
  STREAM_START_ERROR: 'Error establishing connection',
  CONNECTION_CLOSED: 'Connection closed',
  INTERRUPTED: 'Generation was interrupted',
} as const

// Message action button styles
export const MESSAGE_ACTION_BUTTON_STYLES = {
  BASE: 'size-7 text-muted-foreground hover:text-foreground',
  DELETE: 'size-7 text-muted-foreground hover:text-destructive',
  ICON: 'size-4',
} as const

// Message action labels
export const MESSAGE_ACTION_LABELS = {
  COPY: 'Copy',
  COPIED: 'Copied!',
  REGENERATE: 'Regenerate',
  SHOW_PREVIEW: 'Show preview',
  SHOW_SOURCE: 'Show source',
  EDIT: 'Edit',
  DELETE: 'Delete',
  NO_CONTENT: 'No content to copy',
  WAIT_GENERATION: 'Please wait for the current generation to complete',
} as const
