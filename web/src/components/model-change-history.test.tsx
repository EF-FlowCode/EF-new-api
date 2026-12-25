import { AxiosHeaders } from 'axios'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import assert from 'node:assert/strict'
import { afterEach, test } from 'node:test'
import { api } from '@/lib/api'
import { ModelChangeHistory } from './model-change-history'

const adapter = api.defaults.adapter
afterEach(() => {
  cleanup()
  api.defaults.adapter = adapter
})

test('history previews before restore and sends only eligible IDs', async () => {
  const user = userEvent.setup()
  const client = new QueryClient()
  const base = '/api/option/changes'
  const calls: string[] = []
  const rows = [1, 2].map((id) => ({
    id,
    name: 'm' + id,
    previous: '{"unit_price":1}',
    next: '{"unit_price":2}',
    actor_id: 5,
    changed_at: 1,
  }))
  api.defaults.adapter = async (config) => {
    const url = config.url ?? ''
    calls.push(url)
    if (url === base + '/preview')
      assert.deepEqual(JSON.parse(config.data), {
        ids: [1, 2],
        confirmed: false,
      })
    if (url === base + '/restore')
      assert.deepEqual(JSON.parse(config.data), { ids: [1], confirmed: true })
    return {
      config,
      status: 200,
      statusText: 'OK',
      headers: new AxiosHeaders(),
      data: {
        success: true,
        data: url === base ? rows : { ready: [1], skipped: [2] },
      },
    }
  }
  render(
    <QueryClientProvider client={client}>
      <ModelChangeHistory kind='pricing' />
    </QueryClientProvider>
  )
  await user.click(screen.getByRole('button', { name: 'Change history' }))
  await user.click(await screen.findByRole('checkbox', { name: 'm1 #1' }))
  await user.click(screen.getByRole('checkbox', { name: 'm2 #2' }))
  await user.click(screen.getByRole('button', { name: /Preview restore/ }))
  await screen.findByText('Skipped')
  assert.deepEqual(calls, [base, base + '/preview'])
  await user.click(screen.getByRole('button', { name: /Confirm restore/ }))
  await waitFor(() => assert.equal(calls[2], base + '/restore'))
  await waitFor(() => assert.equal(screen.queryByRole('dialog'), null))
  client.clear()
})
