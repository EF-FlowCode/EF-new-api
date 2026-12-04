import assert from 'node:assert/strict'
import { test } from 'node:test'
import { createRiskConfirmStore, findRiskyChanges } from './risky-options'

const saved = [
  { key: 'PasswordLoginEnabled', value: 'true' },
  { key: 'RegisterEnabled', value: 'true' },
  { key: 'SelfUseModeEnabled', value: 'false' },
  { key: 'LogConsumeEnabled', value: 'true' },
  { key: 'RetryTimes', value: '3' },
]

const keys = (updates: Array<{ key: string; value: unknown }>) =>
  findRiskyChanges(updates, saved).map((change) => change.key)

test('turning off password login, registration or usage logging needs confirmation', () => {
  assert.deepEqual(keys([{ key: 'PasswordLoginEnabled', value: false }]), [
    'PasswordLoginEnabled',
  ])
  assert.deepEqual(keys([{ key: 'RegisterEnabled', value: 'false' }]), [
    'RegisterEnabled',
  ])
  assert.deepEqual(keys([{ key: 'LogConsumeEnabled', value: false }]), [
    'LogConsumeEnabled',
  ])
})

test('switching self-use mode in either direction needs confirmation, with its own consequence', () => {
  const on = findRiskyChanges(
    [{ key: 'SelfUseModeEnabled', value: true }],
    saved
  )
  const off = findRiskyChanges(
    [{ key: 'SelfUseModeEnabled', value: false }],
    [{ key: 'SelfUseModeEnabled', value: 'true' }]
  )

  assert.equal(on.length, 1)
  assert.equal(off.length, 1)
  assert.notEqual(on[0].consequence, off[0].consequence)
})

test('the safe direction and unrelated options save without confirmation', () => {
  assert.deepEqual(
    findRiskyChanges(
      [
        { key: 'PasswordLoginEnabled', value: true },
        { key: 'RegisterEnabled', value: true },
        { key: 'LogConsumeEnabled', value: true },
      ],
      [
        { key: 'PasswordLoginEnabled', value: 'false' },
        { key: 'RegisterEnabled', value: 'false' },
        { key: 'LogConsumeEnabled', value: 'false' },
      ]
    ),
    []
  )
  assert.deepEqual(
    keys([
      { key: 'RetryTimes', value: 5 },
      { key: 'DemoSiteEnabled', value: true },
    ]),
    []
  )
})

test('resubmitting a value that is already saved does not ask again', () => {
  assert.deepEqual(
    findRiskyChanges(
      [{ key: 'PasswordLoginEnabled', value: false }],
      [{ key: 'PasswordLoginEnabled', value: 'false' }]
    ),
    []
  )
  assert.deepEqual(keys([{ key: 'SelfUseModeEnabled', value: false }]), [])
})

test('an option whose saved value is unknown is treated as changed', () => {
  assert.deepEqual(
    findRiskyChanges([{ key: 'PasswordLoginEnabled', value: false }], undefined)
      .length,
    1
  )
  assert.deepEqual(
    findRiskyChanges([{ key: 'PasswordLoginEnabled', value: true }], undefined),
    []
  )
})

test('one save reports every risky change it contains', () => {
  assert.deepEqual(
    keys([
      { key: 'RetryTimes', value: 5 },
      { key: 'PasswordLoginEnabled', value: false },
      { key: 'RegisterEnabled', value: false },
    ]),
    ['PasswordLoginEnabled', 'RegisterEnabled']
  )
})

test('a confirmation request waits for the dialog answer', async () => {
  const store = createRiskConfirmStore()
  const unregister = store.registerHost()
  const changes = [{ key: 'PasswordLoginEnabled', consequence: 'x' }]

  const confirmed = store.request(changes)
  assert.deepEqual(store.pending(), changes)
  store.answer(true)
  assert.equal(await confirmed, true)
  assert.equal(store.pending(), null)

  const cancelled = store.request(changes)
  store.answer(false)
  assert.equal(await cancelled, false)

  unregister()
})

test('without a mounted dialog the save is not blocked', async () => {
  const store = createRiskConfirmStore()
  assert.equal(
    await store.request([{ key: 'PasswordLoginEnabled', consequence: 'x' }]),
    true
  )
  assert.equal(store.pending(), null)
})

test('a pending confirmation is cancelled when the dialog goes away or a new one arrives', async () => {
  const store = createRiskConfirmStore()
  const unregister = store.registerHost()

  const first = store.request([{ key: 'RegisterEnabled', consequence: 'a' }])
  const second = store.request([{ key: 'LogConsumeEnabled', consequence: 'b' }])
  assert.equal(await first, false)

  unregister()
  assert.equal(await second, false)
  assert.equal(store.pending(), null)
})
