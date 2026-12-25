import { z } from 'zod'

export const STORAGE_VERSION = 1
// 按会话分键后单个会话值的版本
export const SESSION_STORAGE_VERSION = 2
export const MAX_STORED_MESSAGES = 100
export const MAX_STORED_MESSAGES_BYTES = 1024 * 1024
export const MAX_LOADED_MESSAGES_CHARS = 120_000
export const MAX_LOADED_MESSAGE_CHARS = 40_000
// 单个会话存储值上限（字符数，按 JSON 长度计，附件 data URL 也算在内）
export const MAX_STORED_SESSION_CHARS = 1_000_000
// 全部会话合计上限：浏览器 localStorage 每个站点约 5M 字符，给站内其它数据留余量
export const MAX_STORED_SESSIONS_TOTAL_CHARS = 3_500_000

export const playgroundConfigSchema = z.object({
  model: z.string().optional(),
  group: z.string().optional(),
  temperature: z.number().optional(),
  top_p: z.number().optional(),
  max_tokens: z.number().optional(),
  frequency_penalty: z.number().optional(),
  presence_penalty: z.number().optional(),
  seed: z.number().nullable().optional(),
  stream: z.boolean().optional(),
})

export const parameterEnabledSchema = z.object({
  temperature: z.boolean().optional(),
  top_p: z.boolean().optional(),
  max_tokens: z.boolean().optional(),
  frequency_penalty: z.boolean().optional(),
  presence_penalty: z.boolean().optional(),
  seed: z.boolean().optional(),
})

const messageRoleSchema = z.enum(['user', 'assistant', 'system'])
const messageStatusSchema = z.enum([
  'loading',
  'streaming',
  'complete',
  'error',
])

const sourceSchema = z.object({
  href: z.string(),
  title: z.string(),
})

const reasoningSchema = z.object({
  content: z.string(),
  duration: z.number(),
  startedAt: z.number().optional(),
  completedAt: z.number().optional(),
  durationMs: z.number().optional(),
})

const answerStateSchema = z.object({
  createdAt: z.number().optional(),
  startedAt: z.number().optional(),
  completedAt: z.number().optional(),
  durationMs: z.number().optional(),
  sources: z.array(sourceSchema).optional(),
  reasoning: reasoningSchema.optional(),
  isReasoningStreaming: z.boolean().optional(),
  isReasoningComplete: z.boolean().optional(),
  isContentComplete: z.boolean().optional(),
  status: messageStatusSchema.optional(),
  errorCode: z.string().nullable().optional(),
})

const messageVersionSchema = z.object({
  id: z.string(),
  content: z.string(),
  state: answerStateSchema.optional(),
  parentId: z.string().optional(),
})

const attachmentSchema = z.object({
  kind: z.enum(['image', 'file', 'text']),
  name: z.string(),
  mediaType: z.string(),
  url: z.string().optional(),
  text: z.string().optional(),
})

const messageSchema = z.object({
  key: z.string(),
  from: messageRoleSchema,
  versions: z.array(messageVersionSchema).min(1),
  activeVersion: z.number().int().nonnegative().optional(),
  createdAt: z.number().optional(),
  startedAt: z.number().optional(),
  completedAt: z.number().optional(),
  durationMs: z.number().optional(),
  sources: z.array(sourceSchema).optional(),
  reasoning: reasoningSchema.optional(),
  isReasoningStreaming: z.boolean().optional(),
  isReasoningComplete: z.boolean().optional(),
  isContentComplete: z.boolean().optional(),
  status: messageStatusSchema.optional(),
  errorCode: z.string().nullable().optional(),
  attachments: z.array(attachmentSchema).optional(),
})

export const messagesSchema = z.array(messageSchema)

export const storedMessageSchema = messageSchema

export const sessionSchema = z.object({
  id: z.string(),
  title: z.string(),
  createdAt: z.number(),
  updatedAt: z.number(),
  // 消息逐条校验，单条损坏不连累整个会话
  messages: z.array(z.unknown()),
  systemPrompt: z.string().optional(),
})

export const systemPresetSchema = z.object({
  id: z.string(),
  name: z.string(),
  content: z.string(),
})
