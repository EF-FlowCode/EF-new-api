import { cleanup, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import assert from 'node:assert/strict'
import { afterEach, test } from 'node:test'
import { UpstreamRatioSyncTable } from './upstream-ratio-sync-table'

afterEach(cleanup)

function grid(size: number) {
  const differences = Object.fromEntries(
    Array.from({ length: size }, (_, i) => [
      `price-test-${i}`,
      {
        model_ratio: {
          current: 1,
          upstreams: { a: 2 },
          confidence: { a: true },
        },
      },
    ])
  )
  return (
    <UpstreamRatioSyncTable
      differences={differences}
      resolutions={{}}
      isDisabled={false}
      isSyncing={false}
      onSelectValue={() => {}}
      onUnselectValue={() => {}}
    />
  )
}

test('price sync preserves the current page, clamps it and resets on search', async () => {
  const user = userEvent.setup()
  const view = render(grid(23))
  await user.click(screen.getByRole('button', { name: 'Go to next page' }))
  view.rerender(grid(22))
  assert.ok(screen.getByText('price-test-11'))
  await user.click(screen.getByRole('button', { name: 'Go to next page' }))
  assert.ok(screen.getByText('price-test-21'))
  view.rerender(grid(19))
  assert.ok(screen.getByText('price-test-11'))
  await user.type(screen.getByPlaceholderText('Search model name...'), 'price')
  assert.ok(screen.getByText('price-test-0'))
})
