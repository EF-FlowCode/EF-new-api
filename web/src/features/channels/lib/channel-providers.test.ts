import assert from 'node:assert/strict'
import { test } from 'node:test'
import {
  CHANNEL_TYPES_HIDDEN_ON_CREATE,
  customChannelTypeFromSearch,
  filterChannelProviders,
  getChannelProviderCategory,
  listChannelProviders,
} from './channel-providers'

const identity = (key: string) => key

test('categories follow eflow type ranges', () => {
  assert.equal(getChannelProviderCategory(8), 'custom')
  assert.equal(getChannelProviderCategory(62), 'custom')
  assert.equal(getChannelProviderCategory(63), 'custom')
  for (const type of [1001, 1002, 1003, 1004]) {
    assert.equal(getChannelProviderCategory(type), 'media')
  }
  for (const type of [1, 14, 41, 57, 58, 61]) {
    assert.equal(getChannelProviderCategory(type), 'builtin')
  }
})

test('types hidden on create are listed when editing', () => {
  const creating = listChannelProviders({ isCreating: true }).map((e) => e.type)
  const editing = listChannelProviders({ isCreating: false }).map((e) => e.type)
  for (const type of CHANNEL_TYPES_HIDDEN_ON_CREATE) {
    assert.ok(!creating.includes(type), `create hides #${type}`)
    assert.ok(editing.includes(type), `edit lists #${type}`)
  }
  assert.ok(creating.includes(1) && creating.includes(1004))
})

test('an unknown current type stays selectable', () => {
  const entries = listChannelProviders({ isCreating: false, currentType: 61 })
  const entry = entries.find((e) => e.type === 61)
  assert.equal(entry?.label, '#61')
  // A hidden type chosen by number while creating keeps its label.
  const created = listChannelProviders({ isCreating: true, currentType: 7 })
  assert.equal(created.find((e) => e.type === 7)?.label, 'OhMyGPT')
})

test('filter by category and search by number or label', () => {
  const entries = listChannelProviders({ isCreating: true })
  assert.deepEqual(
    filterChannelProviders(entries, 'all', ' Anthropic ', identity).map(
      (e) => e.type
    ),
    [14]
  )
  assert.deepEqual(
    filterChannelProviders(entries, 'all', '62', identity).map((e) => e.type),
    [62]
  )
  assert.deepEqual(
    filterChannelProviders(entries, 'custom', '', identity).map((e) => e.type),
    [62, 63, 8]
  )
  // Translated labels are searchable too.
  assert.deepEqual(
    filterChannelProviders(entries, 'all', '阿里', (key) =>
      key === 'Ali' ? '阿里' : key
    ).map((e) => e.type),
    [17]
  )
})

test('custom type number only for unlisted positive integers in all / custom', () => {
  const entries = listChannelProviders({ isCreating: true })
  assert.equal(customChannelTypeFromSearch('999', 'all', entries), 999)
  assert.equal(customChannelTypeFromSearch(' 7 ', 'custom', entries), 7)
  assert.equal(customChannelTypeFromSearch('1', 'all', entries), null)
  assert.equal(customChannelTypeFromSearch('999', 'builtin', entries), null)
  assert.equal(customChannelTypeFromSearch('999', 'media', entries), null)
  assert.equal(customChannelTypeFromSearch('0', 'all', entries), null)
  assert.equal(customChannelTypeFromSearch('-3', 'all', entries), null)
  assert.equal(customChannelTypeFromSearch('1e3', 'all', entries), null)
  assert.equal(
    customChannelTypeFromSearch('99999999999999999999', 'all', entries),
    null
  )
})
