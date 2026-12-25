import assert from 'node:assert/strict'
import { describe, test } from 'node:test'
import { renderLogContent } from './format'

// A stand-in for i18next's t: marks the key and fills {{name}} placeholders.
const t = (key: string, opts?: Record<string, unknown>) =>
  `<${key.replace(/{{(\w+)}}/g, (_, name: string) => String(opts?.[name]))}>`

describe('structured log content', () => {
  test('renders every part in the viewer language and joins them', () => {
    assert.equal(
      renderLogContent(
        {
          content_parts: [
            { key: 'Size {{size}}', params: { size: '1024x1024' } },
            { key: 'Image count {{count}}', params: { count: 2 } },
          ],
        },
        t
      ),
      '<Size 1024x1024>, <Image count 2>'
    )
  })

  test('falls back to the stored content for older rows', () => {
    assert.equal(renderLogContent(null, t), null)
    assert.equal(renderLogContent({}, t), null)
    assert.equal(renderLogContent({ content_parts: [] }, t), null)
  })

  test('ignores malformed parts instead of showing a blank text', () => {
    assert.equal(
      renderLogContent(
        { content_parts: [{ key: '' }] } as Parameters<
          typeof renderLogContent
        >[0],
        t
      ),
      null
    )
  })
})
