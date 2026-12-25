/*
 * 移植自上游 web/src/components/ai-elements/__tests__/code-block-editor.test.tsx
 * （vitest + jsdom → eflow 的 bun test + happy-dom + node:test）。
 */
import { cleanup, render } from '@testing-library/react'
import assert from 'node:assert/strict'
import { afterEach, describe, test } from 'node:test'
import { CodeBlockEditor } from '../code-block'

afterEach(() => {
  cleanup()
})

function editorTree(value: string) {
  // A fresh inline onKeyDown per call mirrors PlaygroundMessageEditor, which
  // recreates its handler on every keystroke-driven render.
  return (
    <CodeBlockEditor
      ariaLabel='Edit message'
      language='markdown'
      onChange={() => undefined}
      onKeyDown={() => undefined}
      value={value}
    />
  )
}

describe('CodeBlockEditor', () => {
  test('does not add a second vertical inset to the line-number gutter for multiline source', () => {
    const { getByRole } = render(
      <CodeBlockEditor
        ariaLabel='Plugin source'
        autoFocus={false}
        language='javascript'
        onChange={() => undefined}
        value={'2\n1\n1'}
      />
    )

    const editor = getByRole('textbox', { name: 'Plugin source' })
    const gutters = editor.querySelector<HTMLElement>('.cm-gutters')
    assert.ok(gutters)

    // CodeMirror already offsets each gutter line by the content padding.
    // Extra vertical padding here shifts every number below its source line.
    const style = window.getComputedStyle(gutters)
    assert.equal(style.paddingTop, '0px')
    assert.equal(style.paddingBottom, '0px')
  })

  test('keeps the same editor instance when value and onKeyDown change on rerender', () => {
    const { rerender } = render(editorTree('h'))

    const contentBefore = document.querySelector('.cm-content')
    assert.notEqual(contentBefore, null)

    rerender(editorTree('hi'))

    const contentAfter = document.querySelector('.cm-content')
    // If the EditorView were torn down and rebuilt, the content node would be
    // replaced and the cursor would reset to the document start, making typed
    // characters pile up at the beginning (text appears right-to-left).
    assert.equal(contentAfter, contentBefore)
    assert.ok(contentAfter?.textContent?.includes('hi'))
  })
})
