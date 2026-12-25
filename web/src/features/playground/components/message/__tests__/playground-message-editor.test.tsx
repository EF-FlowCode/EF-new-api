/*
 * 移植自上游 web/src/features/playground/components/message/__tests__/playground-message-editor.test.tsx
 * （vitest + jsdom → eflow 的 bun test + happy-dom + node:test）。5 个场景与上游一致。
 */
import { cleanup, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import i18next from 'i18next'
import assert from 'node:assert/strict'
import { afterEach, before, describe, test } from 'node:test'
import type { Message } from '../../../types'
import { PlaygroundMessageEditor } from '../playground-message-editor'

const leavePrompt = 'You have unsaved changes. Are you sure you want to leave?'

const userMessage: Message = {
  key: 'msg-1',
  from: 'user',
  versions: [{ id: 'v1', content: 'original' }],
}

function recorder() {
  const calls: unknown[][] = []
  const fn = (...args: unknown[]) => {
    calls.push(args)
  }
  return { calls, fn }
}

function renderEditor(options: {
  editText: string
  onCancelEdit?: (open: boolean) => void
}) {
  return render(
    <PlaygroundMessageEditor
      editText={options.editText}
      message={userMessage}
      onCancelEdit={options.onCancelEdit}
      onEditTextChange={() => undefined}
      originalText='original'
    />
  )
}

afterEach(() => {
  cleanup()
})

describe('PlaygroundMessageEditor leave warning', () => {
  before(() => {
    i18next.addResourceBundle('en', 'translation', {
      Cancel: 'Cancel',
      Leave: 'Leave',
      Stay: 'Stay',
      [leavePrompt]: leavePrompt,
    })
  })

  test('cancels immediately when the edit has no unsaved changes', async () => {
    const user = userEvent.setup()
    const onCancelEdit = recorder()

    renderEditor({ editText: 'original', onCancelEdit: onCancelEdit.fn })

    await user.click(screen.getByRole('button', { name: 'Cancel' }))

    assert.deepEqual(onCancelEdit.calls, [[false]])
    assert.equal(screen.queryByText(leavePrompt), null)
  })

  test('leaves the editor after confirming unsaved changes', async () => {
    const user = userEvent.setup()
    const onCancelEdit = recorder()

    renderEditor({ editText: 'changed', onCancelEdit: onCancelEdit.fn })

    await user.click(screen.getByRole('button', { name: 'Cancel' }))
    await user.click(await screen.findByRole('button', { name: 'Leave' }))

    assert.deepEqual(onCancelEdit.calls, [[false]])
  })

  test('keeps the editor open after staying with unsaved changes', async () => {
    const user = userEvent.setup()
    const onCancelEdit = recorder()

    renderEditor({ editText: 'changed', onCancelEdit: onCancelEdit.fn })

    await user.click(screen.getByRole('button', { name: 'Cancel' }))
    await user.click(await screen.findByRole('button', { name: 'Stay' }))

    assert.equal(onCancelEdit.calls.length, 0)
    assert.equal(screen.queryByText(leavePrompt), null)
  })
})

describe('PlaygroundMessageEditor beforeunload guard', () => {
  test('blocks page unload while the edit has unsaved changes', () => {
    renderEditor({ editText: 'changed' })

    const event = new Event('beforeunload', { cancelable: true })
    window.dispatchEvent(event)

    assert.equal(event.defaultPrevented, true)
  })

  test('stops blocking page unload after the edit reverts to the original text', () => {
    const { rerender } = renderEditor({ editText: 'changed' })

    rerender(
      <PlaygroundMessageEditor
        editText='original'
        message={userMessage}
        onEditTextChange={() => undefined}
        originalText='original'
      />
    )

    const event = new Event('beforeunload', { cancelable: true })
    window.dispatchEvent(event)

    assert.equal(event.defaultPrevented, false)
  })
})
