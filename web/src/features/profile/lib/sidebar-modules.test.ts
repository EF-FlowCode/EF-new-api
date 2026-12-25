import assert from 'node:assert/strict'
import { test } from 'node:test'
import {
  applySidebarSwitch,
  isSidebarSwitchOn,
  parseUserSidebarModules,
} from './sidebar-modules'

test('空值和损坏的内容都当作没有隐藏任何项', () => {
  for (const value of [undefined, '', '  ', 'null', '[]', '{bad']) {
    const config = parseUserSidebarModules(value)
    assert.deepEqual(config, {})
    assert.equal(isSidebarSwitchOn(config, 'console', 'log'), true)
  }
})

test('改一个开关不影响已保存的其他项', () => {
  const saved = parseUserSidebarModules(
    '{"console":{"enabled":true,"log":false},"personal":{"enabled":false}}'
  )
  const next = applySidebarSwitch(saved, 'console', 'task', false)
  assert.deepEqual(next, {
    console: { enabled: true, log: false, task: false },
    personal: { enabled: false },
  })
  assert.equal(isSidebarSwitchOn(saved, 'console', 'task'), true)
})
