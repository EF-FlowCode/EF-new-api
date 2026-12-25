import assert from 'node:assert/strict'
import { describe, test } from 'node:test'
import {
  getModelMappingSyncBaseline,
  syncModelsWithMapping,
  type ModelMappingSyncBaseline,
} from './model-mapping-sync'

const EMPTY: ModelMappingSyncBaseline = { aliases: [], targets: [] }

describe('model mapping sync', () => {
  test('a complete pair publishes the request name and hides the raw upstream name', () => {
    const result = syncModelsWithMapping(
      ['gpt-4o-all', 'o3'],
      '{"gpt-4o":"gpt-4o-all","draft":""}',
      EMPTY
    )
    assert.deepEqual(result, {
      models: ['o3', 'gpt-4o'],
      baseline: { aliases: ['gpt-4o'], targets: ['gpt-4o-all'] },
    })
  })

  test('removing a synced pair reverses exactly what the sync did', () => {
    const first = syncModelsWithMapping(
      ['gpt-4o-all', 'o3'],
      '{"gpt-4o":"gpt-4o-all"}',
      EMPTY
    )!
    const second = syncModelsWithMapping(first.models, '', first.baseline)
    assert.deepEqual(second?.models, ['o3', 'gpt-4o-all'])
    assert.deepEqual(second?.baseline, EMPTY)
  })

  test('the baseline treats mappings already reflected in the list as synced', () => {
    const baseline = getModelMappingSyncBaseline(
      '{"alias-a":"raw-a","alias-b":"raw-b"}',
      'alias-a,raw-b'
    )
    assert.deepEqual(baseline, { aliases: ['alias-a'], targets: ['raw-a'] })
    // Deleting the reflected pair undoes it; the unreflected one never
    // touched the list, so its upstream name stays.
    const result = syncModelsWithMapping('alias-a,raw-b', '{}', baseline)
    assert.deepEqual(result?.models, ['raw-b', 'raw-a'])
  })

  test('an invalid mapping leaves the list alone', () => {
    assert.equal(syncModelsWithMapping(['a'], '{bad', EMPTY), null)
    assert.equal(syncModelsWithMapping(['a'], '["a"]', EMPTY), null)
    assert.deepEqual(getModelMappingSyncBaseline('{bad', ['a']), EMPTY)
  })

  test('a baseline from another channel is not carried over (upstream be5e3153d)', () => {
    // Channel A: syncing hid "upstream-model" there.
    const channelA = syncModelsWithMapping(
      'custom-model,upstream-model',
      '{"upstream":"upstream-model"}',
      getModelMappingSyncBaseline('', 'custom-model,upstream-model')
    )!
    assert.deepEqual(channelA.models, ['custom-model', 'upstream'])
    // Channel B starts from its own hydration baseline, so A's hidden target
    // is not restored into B's list.
    const channelB = syncModelsWithMapping(
      'second-model,other-model',
      '{"other":"other-model"}',
      getModelMappingSyncBaseline('', 'second-model,other-model')
    )!
    assert.deepEqual(channelB.models, ['second-model', 'other'])
    // Reusing A's baseline would have leaked A's model into B.
    const leaked = syncModelsWithMapping(
      'second-model,other-model',
      '{"other":"other-model"}',
      channelA.baseline
    )!
    assert.ok(leaked.models.includes('upstream-model'))
  })

  test('rebasing on the current mapping keeps rows deleted without syncing deleted', () => {
    // {"custom-model":"custom-upstream"} was deleted in the editor without
    // syncing; the batch then syncs on top of the current (empty) mapping.
    const rebased = getModelMappingSyncBaseline(
      '',
      'custom-model,upstream-model'
    )
    const result = syncModelsWithMapping(
      'custom-model,upstream-model',
      '{"upstream":"upstream-model"}',
      rebased
    )
    assert.deepEqual(result?.models, ['custom-model', 'upstream'])
  })
})
