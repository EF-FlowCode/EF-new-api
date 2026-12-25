/*
 * eflow: ported from upstream model-mapping-editor.test.tsx (0cde9d94f /
 * db536ec8b), rewritten for bun test + node:assert.
 */
import { act, cleanup, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { createInstance } from 'i18next'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { afterEach, describe, test } from 'node:test'
import { I18nextProvider } from 'react-i18next'
import { ModelMappingEditor } from '../model-mapping-editor'
import { assertFocused, spy, type Spy } from './dom-test-utils'

afterEach(() => cleanup())

// Read from disk: the imported JSON module object is shared with other test
// files, whose global i18next instance may remove bundles from it.
function readLocale(lang: string): { translation: Record<string, string> } {
  return JSON.parse(
    readFileSync(
      new URL(`../../../../i18n/locales/${lang}.json`, import.meta.url),
      'utf8'
    )
  )
}
const en = readLocale('en')
const zh = readLocale('zh')

const zhText = (key: string) => zh.translation[key]

function lastCall(fn: Spy<unknown[]>) {
  return fn.last()
}

describe('ModelMappingEditor', () => {
  test('external mapping changes update the editor without emitting an edit', () => {
    const onChange = spy()
    const view = render(
      <ModelMappingEditor
        value='{"client-a":"upstream-a"}'
        onChange={onChange}
      />
    )
    assert.ok(screen.getByDisplayValue('client-a'))
    assert.ok(screen.getByDisplayValue('upstream-a'))

    view.rerender(
      <ModelMappingEditor
        value='{"client-b":"upstream-b"}'
        onChange={onChange}
      />
    )
    assert.ok(screen.getByDisplayValue('client-b'))
    assert.ok(screen.getByDisplayValue('upstream-b'))
    assert.equal(screen.queryByDisplayValue('client-a'), null)
    assert.equal(onChange.calls.length, 0)
  })

  test('language changes preserve draft mappings and explain the same direction in JSON mode', async () => {
    const i18n = createInstance()
    await i18n.init({
      lng: 'en',
      fallbackLng: 'en',
      resources: { en, zh },
      keySeparator: false,
      interpolation: { escapeValue: false },
    })
    const user = userEvent.setup()
    const onChange = spy()
    render(
      <I18nextProvider i18n={i18n}>
        <ModelMappingEditor value='' onChange={onChange} />
      </I18nextProvider>
    )
    await user.click(screen.getByRole('button', { name: 'Add Mapping' }))
    await user.type(
      screen.getByPlaceholderText('gpt-3.5-turbo'),
      'client-alias'
    )
    await user.type(
      screen.getByPlaceholderText('gpt-3.5-turbo-0125'),
      'provider-model'
    )

    await act(() => i18n.changeLanguage('zh'))
    assert.ok(screen.getByText(zhText('Request Model Name')))
    assert.ok(screen.getByText(zhText('Upstream Model Name')))
    assert.ok(screen.getByDisplayValue('client-alias'))
    assert.ok(screen.getByDisplayValue('provider-model'))

    await user.click(screen.getByRole('tab', { name: zhText('JSON') }))
    assert.ok(
      screen.getByText(
        zhText(
          'JSON keys are request model names; values are upstream model names.'
        )
      )
    )
    const json = '{\n  "client-alias": "provider-model"\n}'
    assert.equal(
      (
        screen.getByRole('textbox', {
          name: zhText('Model Mapping'),
        }) as HTMLTextAreaElement
      ).value,
      json
    )
    assert.deepEqual(lastCall(onChange), [json])
  })

  test('a new row focuses its request field and both fields offer searchable model options', async () => {
    const user = userEvent.setup()
    const onChange = spy()
    render(
      <ModelMappingEditor
        value=''
        onChange={onChange}
        sourceModelOptions={['alpha-model', 'beta-model']}
        targetModelOptions={['upstream-a']}
      />
    )
    await user.click(screen.getByRole('button', { name: 'Add Mapping' }))
    const source = screen.getByRole('combobox', { name: 'Request Model Name' })
    await waitFor(() => assertFocused(source))
    assert.equal(source.getAttribute('aria-expanded'), 'true')
    // An empty draft row is not written to the mapping.
    assert.equal(onChange.calls.length, 0)

    await user.type(source, 'bet')
    assert.equal(screen.queryByRole('option', { name: 'alpha-model' }), null)
    await user.click(screen.getByRole('option', { name: 'beta-model' }))
    assert.equal((source as HTMLInputElement).value, 'beta-model')
    assert.deepEqual(lastCall(onChange), ['{\n  "beta-model": ""\n}'])

    await user.click(
      screen.getByRole('combobox', { name: 'Upstream Model Name' })
    )
    await user.click(screen.getByRole('option', { name: 'upstream-a' }))
    assert.deepEqual(lastCall(onChange), ['{\n  "beta-model": "upstream-a"\n}'])
  })

  test('the row filter appears from six mappings and narrows the visible rows by either name', async () => {
    const user = userEvent.setup()
    const five = JSON.stringify(
      Object.fromEntries([1, 2, 3, 4, 5].map((n) => [`alpha-${n}`, `up-${n}`]))
    )
    const view = render(
      <ModelMappingEditor value={five} onChange={() => undefined} />
    )
    assert.equal(
      screen.queryByRole('textbox', { name: 'Filter mappings' }),
      null
    )

    const six = JSON.stringify({ ...JSON.parse(five), 'beta-6': 'up-6' })
    view.rerender(<ModelMappingEditor value={six} onChange={() => undefined} />)
    const filter = screen.getByRole('textbox', { name: 'Filter mappings' })
    await user.type(filter, 'beta')
    assert.equal(
      screen.getAllByRole('combobox', { name: 'Request Model Name' }).length,
      1
    )
    assert.ok(screen.getByDisplayValue('beta-6'))
    assert.ok(screen.getByText('Showing 1 of 6 mappings'))

    await user.clear(filter)
    await user.type(filter, 'up-2')
    assert.ok(screen.getByDisplayValue('alpha-2'))
    assert.ok(screen.getByText('Showing 1 of 6 mappings'))
  })

  test('a repeated request name is flagged and blocks the mapping value', async () => {
    const user = userEvent.setup()
    const onChange = spy()
    render(<ModelMappingEditor value='{"dup":"a"}' onChange={onChange} />)
    await user.click(screen.getByRole('button', { name: 'Add Mapping' }))
    const sources = screen.getAllByRole('combobox', {
      name: 'Request Model Name',
    })
    await user.type(sources[1], 'dup')
    assert.ok(screen.getByText('Duplicate source model(s): dup'))
    assert.ok(
      screen.getByText('Duplicate source model mappings are not allowed')
    )
    const emitted = lastCall(onChange)?.[0] as string
    assert.throws(() => JSON.parse(emitted))
  })

  test('the batch button is only offered when the caller handles it', async () => {
    const user = userEvent.setup()
    const onBatchAdd = spy()
    const view = render(
      <ModelMappingEditor value='' onChange={() => undefined} />
    )
    assert.equal(screen.queryByRole('button', { name: 'Batch Add' }), null)

    view.rerender(
      <ModelMappingEditor
        value=''
        onChange={() => undefined}
        onBatchAdd={onBatchAdd}
      />
    )
    await user.click(screen.getByRole('button', { name: 'Batch Add' }))
    assert.equal(onBatchAdd.calls.length, 1)
  })

  test('a draft request with a known request name appends a row, focuses the upstream field, and stays unsaved until completed', async () => {
    const onChange = spy()
    const handled = spy()
    render(
      <ModelMappingEditor
        value=''
        onChange={onChange}
        draftRequest={{ from: 'alias', to: '', token: 1 }}
        onDraftRequestHandled={handled}
      />
    )
    await waitFor(() =>
      assertFocused(
        screen.getByRole('combobox', { name: 'Upstream Model Name' })
      )
    )
    assert.equal(
      (
        screen.getByRole('combobox', {
          name: 'Request Model Name',
        }) as HTMLInputElement
      ).value,
      'alias'
    )
    assert.equal(handled.calls.length, 1)
    assert.equal(onChange.calls.length, 0)
  })

  test('a draft request with only the upstream name focuses the request field, and a known request name reuses its existing row', async () => {
    const view = render(
      <ModelMappingEditor
        value='{"alias":"old"}'
        onChange={() => undefined}
        draftRequest={{ from: '', to: 'up-1', token: 1 }}
      />
    )
    await waitFor(() => {
      const requestFields = screen.getAllByRole('combobox', {
        name: 'Request Model Name',
      })
      assert.equal(requestFields.length, 2)
      assertFocused(requestFields[1])
    })
    assert.ok(screen.getByDisplayValue('up-1'))

    view.rerender(
      <ModelMappingEditor
        value='{"alias":"old"}'
        onChange={() => undefined}
        draftRequest={{ from: 'alias', to: '', token: 2 }}
      />
    )
    await waitFor(() =>
      assertFocused(
        screen.getAllByRole('combobox', { name: 'Upstream Model Name' })[0]
      )
    )
    assert.equal(
      screen.getAllByRole('combobox', { name: 'Request Model Name' }).length,
      2
    )
  })

  test('a draft request can ask for the request field of an existing row', async () => {
    render(
      <ModelMappingEditor
        value='{"alias":"old"}'
        onChange={() => undefined}
        draftRequest={{ from: 'alias', to: 'old', focus: 'from', token: 1 }}
      />
    )
    await waitFor(() =>
      assertFocused(
        screen.getByRole('combobox', { name: 'Request Model Name' })
      )
    )
    assert.equal(
      screen.getAllByRole('combobox', { name: 'Request Model Name' }).length,
      1
    )
  })

  test('commit fires once an edit settles on Enter or when focus leaves, not per keystroke', async () => {
    const user = userEvent.setup()
    const onCommit = spy()
    render(
      <>
        <ModelMappingEditor
          value='{"alias":""}'
          onChange={() => undefined}
          onCommit={onCommit}
        />
        <button type='button'>outside</button>
      </>
    )
    const upstream = screen.getByRole('combobox', {
      name: 'Upstream Model Name',
    })
    await user.type(upstream, 'up-1')
    assert.equal(onCommit.calls.length, 0)
    await user.keyboard('{Enter}')
    assert.equal(onCommit.calls.length, 1)
    assert.deepEqual(lastCall(onCommit), ['{\n  "alias": "up-1"\n}'])

    await user.click(
      screen.getByRole('combobox', { name: 'Request Model Name' })
    )
    assert.equal(onCommit.calls.length, 1)
    await user.click(screen.getByRole('button', { name: 'outside' }))
    assert.equal(onCommit.calls.length, 2)
  })
})
