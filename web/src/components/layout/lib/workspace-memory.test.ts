import assert from 'node:assert/strict'
import { test } from 'node:test'
import { createWorkspaceMemory } from './workspace-memory'
import { WORKSPACE_IDS } from './workspace-resolution'

function fakeStorage(initial: Record<string, string> = {}) {
  const data = new Map(Object.entries(initial))
  return {
    data,
    getItem: (key: string) => data.get(key) ?? null,
    setItem: (key: string, value: string) => {
      data.set(key, value)
    },
  }
}

test('没有记录时返回 null，写入后能读回', () => {
  const memory = createWorkspaceMemory(() => fakeStorage())
  assert.equal(memory.get(), null)
  memory.set(WORKSPACE_IDS.SYSTEM_SETTINGS)
  assert.equal(memory.get(), WORKSPACE_IDS.SYSTEM_SETTINGS)
})

test('记录写进存储，刷新后（新实例）仍在', () => {
  const storage = fakeStorage()
  createWorkspaceMemory(() => storage).set(WORKSPACE_IDS.SYSTEM_SETTINGS)
  const afterReload = createWorkspaceMemory(() => storage)
  assert.equal(afterReload.get(), WORKSPACE_IDS.SYSTEM_SETTINGS)
})

test('存储里的非法值按没有记录处理', () => {
  const storage = fakeStorage({ 'eflow:sidebar-workspace': 'something-else' })
  assert.equal(createWorkspaceMemory(() => storage).get(), null)
})

test('存储不可用时只记在内存里，不抛错', () => {
  const broken = createWorkspaceMemory(() => {
    throw new Error('storage disabled')
  })
  assert.equal(broken.get(), null)
  broken.set(WORKSPACE_IDS.DEFAULT)
  assert.equal(broken.get(), WORKSPACE_IDS.DEFAULT)

  const missing = createWorkspaceMemory(() => null)
  missing.set(WORKSPACE_IDS.SYSTEM_SETTINGS)
  assert.equal(missing.get(), WORKSPACE_IDS.SYSTEM_SETTINGS)
})

test('只在记录变化时通知订阅者，取消订阅后不再通知', () => {
  const memory = createWorkspaceMemory(() => fakeStorage())
  let calls = 0
  const unsubscribe = memory.subscribe(() => {
    calls += 1
  })
  memory.set(WORKSPACE_IDS.SYSTEM_SETTINGS)
  memory.set(WORKSPACE_IDS.SYSTEM_SETTINGS)
  assert.equal(calls, 1)
  memory.set(WORKSPACE_IDS.DEFAULT)
  assert.equal(calls, 2)
  unsubscribe()
  memory.set(WORKSPACE_IDS.SYSTEM_SETTINGS)
  assert.equal(calls, 2)
})
