/*
 * eflow: ported from upstream model-mapping-batch-dialog.test.tsx (0cde9d94f /
 * db536ec8b) for the Radix rewrite. Differences: the model-list sync checkbox
 * starts off (site owner decision) unless the caller turns it on, and models
 * are picked from a flat checklist with "Select all".
 */
import { cleanup, render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import assert from 'node:assert/strict'
import { afterEach, describe, test } from 'node:test'
import {
  ModelMappingBatchDialog,
  type ModelMappingBatchResult,
} from '../model-mapping-batch-dialog'
import { spy } from './dom-test-utils'

afterEach(() => cleanup())

function checked(element: HTMLElement) {
  return element.getAttribute('aria-checked') === 'true'
}

function addButton(count: number) {
  return screen.getByRole('button', {
    name: `Add ${count} mapping(s)`,
  }) as HTMLButtonElement
}

describe('ModelMappingBatchDialog', () => {
  test('creating user aliases starts unselected, previews request-to-upstream pairs, and skips unchanged names', async () => {
    const user = userEvent.setup()
    const onApply = spy<[ModelMappingBatchResult]>()
    render(
      <ModelMappingBatchDialog
        open
        onOpenChange={() => undefined}
        upstreamModels={['gpt-4o-all', 'o3']}
        channelModels={['gpt-4o-all']}
        onApply={onApply}
      />
    )
    assert.ok(
      checked(screen.getByRole('radio', { name: 'Create aliases for users' }))
    )
    assert.match(
      screen.getByRole('combobox', { name: 'Rule' }).textContent ?? '',
      /Strip suffix/
    )
    assert.equal(
      checked(screen.getByRole('checkbox', { name: 'gpt-4o-all' })),
      false
    )
    assert.equal(addButton(0).disabled, true)
    assert.ok(
      screen.getByText(
        'Example: users call gpt-4o; upstream receives gpt-4o-all.'
      )
    )

    await user.click(screen.getByRole('checkbox', { name: 'gpt-4o-all' }))
    await user.click(screen.getByRole('checkbox', { name: 'o3' }))
    assert.ok(screen.getByText('Enter a rule to preview mappings.'))
    assert.equal(screen.queryByText(/unchanged by the rule/), null)
    await user.type(screen.getByRole('textbox', { name: 'Suffix' }), '-all')
    const preview = within(screen.getByRole('list', { name: 'Preview' }))
    assert.equal(preview.getByRole('listitem').textContent, 'gpt-4ogpt-4o-all')
    assert.ok(screen.getByText('1 model(s) unchanged by the rule were skipped'))
    // The model-list sync is opt-in.
    assert.equal(
      checked(
        screen.getByRole('checkbox', { name: /Publish the request names/ })
      ),
      false
    )
    assert.equal(onApply.calls.length, 0)
    await user.click(addButton(1))
    assert.deepEqual(onApply.calls, [
      [{ pairs: [{ from: 'gpt-4o', to: 'gpt-4o-all' }], syncModels: false }],
    ])
  })

  test('the caller can start with the model-list sync on', async () => {
    const user = userEvent.setup()
    const onApply = spy<[ModelMappingBatchResult]>()
    render(
      <ModelMappingBatchDialog
        open
        onOpenChange={() => undefined}
        upstreamModels={['gpt-4o-all']}
        channelModels={[]}
        defaultSyncModels
        onApply={onApply}
      />
    )
    await user.click(screen.getByRole('checkbox', { name: 'gpt-4o-all' }))
    await user.type(screen.getByRole('textbox', { name: 'Suffix' }), '-all')
    await user.click(addButton(1))
    assert.deepEqual(onApply.last(), [
      { pairs: [{ from: 'gpt-4o', to: 'gpt-4o-all' }], syncModels: true },
    ])
  })

  test('changing upstream names preserves the request name and offers no model-list sync', async () => {
    const user = userEvent.setup()
    const onApply = spy<[ModelMappingBatchResult]>()
    render(
      <ModelMappingBatchDialog
        open
        onOpenChange={() => undefined}
        channelModels={['gemini-2.5-flash']}
        defaultSyncModels
        onApply={onApply}
      />
    )
    assert.ok(
      checked(
        screen.getByRole('radio', { name: 'Change upstream model names' })
      )
    )
    assert.equal(
      screen.queryByRole('checkbox', { name: /Publish the request names/ }),
      null
    )
    await user.click(screen.getByRole('checkbox', { name: 'gemini-2.5-flash' }))
    await user.type(screen.getByRole('textbox', { name: 'Suffix' }), '-all')
    await user.click(addButton(1))
    assert.deepEqual(onApply.last(), [
      {
        pairs: [{ from: 'gemini-2.5-flash', to: 'gemini-2.5-flash-all' }],
        syncModels: false,
      },
    ])
  })

  test('switching the model list clears selection without changing the chosen task or naming rule', async () => {
    const user = userEvent.setup()
    const onApply = spy<[ModelMappingBatchResult]>()
    render(
      <ModelMappingBatchDialog
        open
        onOpenChange={() => undefined}
        upstreamModels={['gpt-4o-all']}
        channelModels={['claude-all']}
        onApply={onApply}
      />
    )
    await user.click(screen.getByRole('checkbox', { name: 'gpt-4o-all' }))
    await user.type(screen.getByRole('textbox', { name: 'Suffix' }), '-all')
    await user.click(screen.getByRole('tab', { name: /Channel models/ }))
    assert.ok(
      checked(screen.getByRole('radio', { name: 'Create aliases for users' }))
    )
    assert.equal(
      (screen.getByRole('textbox', { name: 'Suffix' }) as HTMLInputElement)
        .value,
      '-all'
    )
    assert.equal(addButton(0).disabled, true)
    await user.click(screen.getByRole('checkbox', { name: 'claude-all' }))
    await user.click(addButton(1))
    assert.deepEqual(onApply.last(), [
      { pairs: [{ from: 'claude', to: 'claude-all' }], syncModels: false },
    ])
  })

  test('creating aliases from channel models reports conflicts and can opt into model-list syncing', async () => {
    const user = userEvent.setup()
    const onApply = spy<[ModelMappingBatchResult]>()
    render(
      <ModelMappingBatchDialog
        open
        onOpenChange={() => undefined}
        channelModels={['claude-all', 'claude-latest']}
        onApply={onApply}
      />
    )
    assert.equal(screen.queryByRole('tab'), null)
    await user.click(
      screen.getByRole('radio', { name: 'Create aliases for users' })
    )
    await user.click(screen.getByRole('checkbox', { name: 'claude-all' }))
    await user.click(screen.getByRole('checkbox', { name: 'claude-latest' }))
    await user.type(
      screen.getByRole('textbox', { name: 'Suffix' }),
      '-all, -latest'
    )
    assert.ok(
      screen.getByText(
        '1 model(s) skipped because another model derives the same request name'
      )
    )
    await user.click(
      screen.getByRole('checkbox', { name: /Publish the request names/ })
    )
    await user.click(addButton(1))
    assert.deepEqual(onApply.last(), [
      { pairs: [{ from: 'claude', to: 'claude-all' }], syncModels: true },
    ])
  })

  test('the alias task can add a prefix and only shows fields for the selected rule', async () => {
    const user = userEvent.setup()
    const onApply = spy<[ModelMappingBatchResult]>()
    render(
      <ModelMappingBatchDialog
        open
        onOpenChange={() => undefined}
        upstreamModels={['gpt-4o']}
        channelModels={[]}
        onApply={onApply}
      />
    )
    await user.click(screen.getByRole('checkbox', { name: 'gpt-4o' }))
    assert.equal(screen.queryByRole('textbox', { name: 'Prefix' }), null)
    await user.click(screen.getByRole('combobox', { name: 'Rule' }))
    await user.click(await screen.findByRole('option', { name: 'Add prefix' }))
    assert.equal(screen.queryByRole('textbox', { name: 'Suffix' }), null)
    await user.type(screen.getByRole('textbox', { name: 'Prefix' }), 'team/')
    await user.click(addButton(1))
    assert.deepEqual(onApply.last(), [
      { pairs: [{ from: 'team/gpt-4o', to: 'gpt-4o' }], syncModels: false },
    ])
  })

  test('replacement previews include every selected model even when several share an upstream target', async () => {
    const user = userEvent.setup()
    const onApply = spy<[ModelMappingBatchResult]>()
    const models = [
      'gpt-4o-a',
      'gpt-4oa',
      ...Array.from({ length: 8 }, (_, n) => `gpt-${n}`),
    ]
    render(
      <ModelMappingBatchDialog
        open
        onOpenChange={() => undefined}
        channelModels={models}
        onApply={onApply}
      />
    )
    await user.click(screen.getByRole('checkbox', { name: 'Select all' }))
    await user.click(screen.getByRole('combobox', { name: 'Rule' }))
    await user.click(
      await screen.findByRole('option', { name: 'Replace text' })
    )
    await user.type(screen.getByRole('textbox', { name: 'Find' }), '-')
    const preview = within(screen.getByRole('list', { name: 'Preview' }))
    assert.equal(preview.getAllByRole('listitem').length, 10)
    assert.equal(preview.getAllByText('gpt4oa').length, 2)
    await user.click(addButton(10))
    assert.deepEqual(onApply.last(), [
      {
        pairs: models.map((from) => ({ from, to: from.replaceAll('-', '') })),
        syncModels: false,
      },
    ])
  })

  test('searching narrows the checklist and select all only takes the visible models', async () => {
    const user = userEvent.setup()
    const onApply = spy<[ModelMappingBatchResult]>()
    render(
      <ModelMappingBatchDialog
        open
        onOpenChange={() => undefined}
        channelModels={['gpt-4o', 'gpt-4o-mini', 'claude-3']}
        onApply={onApply}
      />
    )
    await user.type(
      screen.getByRole('textbox', { name: 'Search models...' }),
      'gpt'
    )
    assert.equal(screen.queryByRole('checkbox', { name: 'claude-3' }), null)
    await user.click(screen.getByRole('checkbox', { name: 'Select all' }))
    assert.ok(screen.getByText('Selected 2'))
    await user.type(screen.getByRole('textbox', { name: 'Suffix' }), '-x')
    await user.click(addButton(2))
    assert.deepEqual(
      onApply.last()?.[0].pairs.map((pair) => pair.from),
      ['gpt-4o', 'gpt-4o-mini']
    )
  })

  test('cancelling after configuring a rule does not apply mappings', async () => {
    const user = userEvent.setup()
    const onApply = spy<[ModelMappingBatchResult]>()
    const onOpenChange = spy<[boolean]>()
    render(
      <ModelMappingBatchDialog
        open
        onOpenChange={onOpenChange}
        channelModels={['gpt-4o']}
        onApply={onApply}
      />
    )
    await user.click(screen.getByRole('checkbox', { name: 'gpt-4o' }))
    await user.type(screen.getByRole('textbox', { name: 'Suffix' }), '-all')
    await user.click(screen.getByRole('button', { name: 'Cancel' }))
    assert.deepEqual(onOpenChange.calls, [[false]])
    assert.equal(onApply.calls.length, 0)
  })
})
