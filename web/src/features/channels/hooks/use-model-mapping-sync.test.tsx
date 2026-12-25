import { useForm } from 'react-hook-form'
import { act, cleanup, renderHook } from '@testing-library/react'
import assert from 'node:assert/strict'
import { afterEach, describe, test } from 'node:test'
import {
  CHANNEL_FORM_DEFAULT_VALUES,
  type ChannelFormValues,
} from '../lib/channel-form'
import { useModelMappingSync } from './use-model-mapping-sync'

afterEach(() => cleanup())

function setup(models: string, mapping: string) {
  return renderHook(() => {
    const form = useForm<ChannelFormValues>({
      defaultValues: {
        ...CHANNEL_FORM_DEFAULT_VALUES,
        models,
        model_mapping: mapping,
      },
    })
    return { form, sync: useModelMappingSync(form) }
  })
}

describe('useModelMappingSync', () => {
  test('is off until switched on', () => {
    const { result } = setup('a', '')
    assert.equal(result.current.sync.syncEnabled, false)
    act(() => result.current.sync.setSyncEnabled(true))
    assert.equal(result.current.sync.syncEnabled, true)
  })

  test('syncs the form model list from the hydration baseline', () => {
    const { result } = setup('alias-a,raw-b', '{"alias-a":"raw-a"}')
    act(() =>
      result.current.sync.resetTo({ aliases: ['alias-a'], targets: ['raw-a'] })
    )
    act(() => result.current.sync.syncModels('{"alias-b":"raw-b"}'))
    // alias-a was published by the (pre-existing) mapping and is undone;
    // raw-a comes back; raw-b is hidden behind its new alias.
    assert.equal(result.current.form.getValues('models'), 'raw-a,alias-b')
  })

  test('a step sync rebases on the previous mapping first', () => {
    const { result } = setup('custom-model,upstream-model', '')
    // A stale baseline from another channel must not leak in.
    act(() =>
      result.current.sync.resetTo({ aliases: [], targets: ['other-model'] })
    )
    act(() =>
      result.current.sync.syncChange('', '{"upstream":"upstream-model"}')
    )
    assert.equal(
      result.current.form.getValues('models'),
      'custom-model,upstream'
    )
  })
})
