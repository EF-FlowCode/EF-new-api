import assert from 'node:assert/strict'
import { test } from 'node:test'
import type { Channel } from '../types'
import {
  CHANNEL_FORM_DEFAULT_VALUES,
  transformChannelToFormDefaults,
  transformFormDataToCreatePayload,
} from './channel-form'

function savedSettings(
  overrides: Partial<typeof CHANNEL_FORM_DEFAULT_VALUES>
): Record<string, unknown> {
  return JSON.parse(
    transformFormDataToCreatePayload({
      ...CHANNEL_FORM_DEFAULT_VALUES,
      name: 'ollama',
      models: 'llama3',
      key: 'test-key',
      type: 4,
      ...overrides,
    }).channel.settings as string
  )
}

test('stores the Ollama OpenAI-compatible chat switch only on Ollama channels', () => {
  assert.equal(savedSettings({}).ollama_openai_chat, undefined)
  assert.equal(
    savedSettings({ ollama_openai_chat: true }).ollama_openai_chat,
    true
  )
  const other = savedSettings({
    type: 1,
    ollama_openai_chat: true,
    settings: JSON.stringify({ ollama_openai_chat: true }),
  })
  assert.equal(other.ollama_openai_chat, undefined)

  const loaded = transformChannelToFormDefaults({
    id: 1,
    type: 4,
    name: 'ollama',
    key: '',
    models: 'llama3',
    group: 'default',
    status: 1,
    settings: JSON.stringify({ ollama_openai_chat: true }),
    channel_info: { is_multi_key: false, multi_key_mode: 'random' },
  } as unknown as Channel)
  assert.equal(loaded.ollama_openai_chat, true)
})
