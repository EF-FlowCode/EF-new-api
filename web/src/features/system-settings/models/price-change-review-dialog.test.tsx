import { AxiosHeaders } from 'axios'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import assert from 'node:assert/strict'
import { afterEach, test } from 'node:test'
import { api } from '@/lib/api'
import { PriceChangeReviewDialog } from './price-change-review-dialog'
import {
  PRICING_OPTION_KEYS,
  type PricingOptionRecords,
  type ResolutionsMap,
} from './upstream-ratio-sync-helpers'

const original = api.defaults.adapter
afterEach(() => {
  cleanup()
  api.defaults.adapter = original
})

test('sync requires explicit approval for existing prices and drops invalid rules', async () => {
  const user = userEvent.setup()
  const client = new QueryClient()
  const current = Object.fromEntries(
    PRICING_OPTION_KEYS.map((key) => [key, {}])
  ) as PricingOptionRecords
  current.ModelPrice.old = 0
  const source = {
    old: { model_price: 1 },
    added: { model_price: 2 },
    broken: { billing_mode: 'tiered_expr', billing_expr: 'bad(' },
  }
  api.defaults.adapter = async (config) => {
    assert.equal(config.url, '/api/option/price-preview')
    const payload = JSON.parse(config.data)
    return {
      config,
      status: 200,
      statusText: 'OK',
      headers: new AxiosHeaders(),
      data: {
        success: true,
        data: payload.rules.map((rule: { mode: string; price?: number }) =>
          rule.mode === 'price'
            ? { amount: rule.price }
            : { reason: rule.mode === 'missing' ? 'missing' : 'invalid' }
        ),
      },
    }
  }
  const sent: ResolutionsMap[] = []
  render(
    <QueryClientProvider client={client}>
      <PriceChangeReviewDialog
        sync={{ current, source }}
        onConfirm={(confirmed: ResolutionsMap) => sent.push(confirmed)}
        isSaving={false}
        onOpenChange={() => {}}
      />
    </QueryClientProvider>
  )
  const save = screen.getByRole('button', {
    name: 'Confirm and save',
  }) as HTMLButtonElement
  await waitFor(() => assert.equal(save.disabled, false))
  await user.click(save)
  assert.deepEqual(sent[0], { added: source.added })
  await user.click(
    screen.getByRole('checkbox', {
      name: 'Replace the existing price for this model',
    })
  )
  await user.click(save)
  assert.deepEqual(sent[1], { added: source.added, old: source.old })
  client.clear()
})
