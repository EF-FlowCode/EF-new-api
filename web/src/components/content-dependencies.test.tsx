import { cleanup, render } from '@testing-library/react'
import DOMPurify from 'dompurify'
import assert from 'node:assert/strict'
import { afterEach, test } from 'node:test'
import { MathBlock, MathInline } from './ai-elements/response-math'
import { HtmlContent } from './html-content'

afterEach(cleanup)

// Check removal of disallowed markup in real Chromium via web-sanitize.
// happy-dom does not implement the parser behavior DOMPurify relies on.
test('footer HTML keeps ordinary links and formatting', () => {
  assert.equal(DOMPurify.isSupported, true, 'DOMPurify needs a compatible DOM')
  const { container } = render(
    <HtmlContent content='<p><strong>Help</strong> <a href="/docs">Docs</a></p>' />
  )
  assert.equal(container.querySelector('strong')?.textContent, 'Help')
  assert.equal(container.querySelector('a')?.getAttribute('href'), '/docs')
})

test('inline and display math render through the application KaTeX adapter', () => {
  const { container } = render(
    <>
      <MathInline content='x^2' />
      <MathBlock content='a+b=c' />
    </>
  )
  assert.equal(container.querySelectorAll('.katex').length, 2)
  assert.equal(container.querySelectorAll('.katex-display').length, 1)
  assert.equal(container.querySelectorAll('math').length, 2)
})
