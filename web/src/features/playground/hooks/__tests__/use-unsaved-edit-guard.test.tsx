import { act, renderHook } from '@testing-library/react'
import assert from 'node:assert/strict'
import { describe, test } from 'node:test'
import { useUnsavedEditGuard } from '../use-unsaved-edit-guard'

function setup(isEditing: boolean, hasUnsavedChanges: boolean) {
  const log: string[] = []
  const hook = renderHook(() =>
    useUnsavedEditGuard({
      isEditing,
      hasUnsavedChanges,
      closeEditor: () => log.push('close'),
    })
  )
  return { hook, log }
}

describe('useUnsavedEditGuard', () => {
  test('runs the action at once when nothing is being edited', () => {
    const { hook, log } = setup(false, false)
    act(() => hook.result.current.runGuarded(() => log.push('switch')))
    assert.deepEqual(log, ['switch'])
    assert.equal(hook.result.current.isConfirmOpen, false)
  })

  test('closes an unchanged editor and runs the action', () => {
    const { hook, log } = setup(true, false)
    act(() => hook.result.current.runGuarded(() => log.push('switch')))
    assert.deepEqual(log, ['close', 'switch'])
  })

  test('waits for Leave before discarding unsaved changes', () => {
    const { hook, log } = setup(true, true)
    act(() => hook.result.current.runGuarded(() => log.push('switch')))
    assert.deepEqual(log, [])
    assert.equal(hook.result.current.isConfirmOpen, true)

    act(() => hook.result.current.confirmLeave())
    assert.deepEqual(log, ['close', 'switch'])
    assert.equal(hook.result.current.isConfirmOpen, false)
  })

  test('Stay keeps the editor and drops the action', () => {
    const { hook, log } = setup(true, true)
    act(() => hook.result.current.runGuarded(() => log.push('clear')))
    act(() => hook.result.current.stay())
    assert.deepEqual(log, [])
    assert.equal(hook.result.current.isConfirmOpen, false)
  })
})
