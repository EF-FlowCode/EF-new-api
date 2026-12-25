import assert from 'node:assert/strict'
import { test } from 'node:test'
import {
  canManuallyFetchModels,
  CHANNEL_TYPE_OPTIONS,
  CHANNEL_TYPE_SGLANG,
  CHANNEL_TYPE_VLLM,
  isModelFetchableChannel,
} from '../constants'
import { CHANNEL_FORM_DEFAULT_VALUES, channelFormSchema } from './channel-form'
import { getChannelTypeIcon, getKeyPromptForType } from './channel-utils'

const inferenceTypes = [CHANNEL_TYPE_VLLM, CHANNEL_TYPE_SGLANG]

test('vLLM and SGLang use the upstream channel type numbers', () => {
  assert.equal(CHANNEL_TYPE_VLLM, 62)
  assert.equal(CHANNEL_TYPE_SGLANG, 63)
  const options = new Map(CHANNEL_TYPE_OPTIONS.map((o) => [o.value, o.label]))
  assert.equal(options.get(62), 'vLLM')
  assert.equal(options.get(63), 'SGLang')
  assert.equal(getChannelTypeIcon(62), 'Vllm')
})

test('vLLM and SGLang require an API address and can fetch models', () => {
  for (const type of inferenceTypes) {
    const base = {
      ...CHANNEL_FORM_DEFAULT_VALUES,
      name: 'local',
      models: 'qwen3',
      key: 'EMPTY',
      type,
    }
    const missing = channelFormSchema.safeParse({ ...base, base_url: ' ' })
    assert.equal(missing.success, false)
    assert.ok(
      !missing.success &&
        missing.error.issues.some((issue) => issue.path[0] === 'base_url')
    )
    assert.equal(
      channelFormSchema.safeParse({
        ...base,
        base_url: 'http://127.0.0.1:8000',
      }).success,
      true
    )
    assert.equal(isModelFetchableChannel(type), true)
    assert.match(getKeyPromptForType(type), /EMPTY/)
  }
  // Other types keep their optional address.
  assert.equal(
    channelFormSchema.safeParse({
      ...CHANNEL_FORM_DEFAULT_VALUES,
      name: 'openai',
      models: 'gpt-4o',
      key: 'sk-test',
      type: 1,
    }).success,
    true
  )
})

test('Codex and VolcEngine channels can fetch upstream models', () => {
  // 后端 Codex 走 service/codex_channel_models.go，火山引擎走 /api/v3/models。
  assert.equal(isModelFetchableChannel(57), true)
  assert.equal(isModelFetchableChannel(45), true)
  // 58 在 eflow 里不是上游的新渠道类型，不开放。
  assert.equal(isModelFetchableChannel(58), false)
})

test('DoubaoVideo channels can fetch upstream models manually, not auto-sync', () => {
  assert.equal(canManuallyFetchModels(54), true)
  // 自动同步设置仍只对 MODEL_FETCHABLE_TYPES 开放。
  assert.equal(isModelFetchableChannel(54), false)
  assert.equal(canManuallyFetchModels(45), true)
  assert.equal(canManuallyFetchModels(58), false)
})
