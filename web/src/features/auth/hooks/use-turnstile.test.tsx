import type { ReactNode } from 'react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, cleanup, renderHook } from '@testing-library/react'
import assert from 'node:assert/strict'
import { afterEach, test } from 'node:test'
import { STATUS_QUERY_KEY } from '@/lib/status-query'
import { useTurnstile } from './use-turnstile'

afterEach(cleanup)

test('each action consumes a fresh challenge, including same-render submissions', () => {
  const client = new QueryClient()
  client.setQueryData(STATUS_QUERY_KEY, {
    turnstile_check: true,
    turnstile_site_key: 'test',
  })
  const { result } = renderHook(useTurnstile, {
    wrapper: ({ children }: { children: ReactNode }) => (
      <QueryClientProvider client={client}>{children}</QueryClientProvider>
    ),
  })
  act(() => {
    result.current.setTurnstileToken('first')
    assert.equal(result.current.consumeTurnstileToken(), 'first')
    assert.equal(result.current.consumeTurnstileToken(), null)
  })
  assert.equal(result.current.challengeId, 1)
  act(() => {
    result.current.setTurnstileToken('expired')
    result.current.clearTurnstileToken()
    assert.equal(result.current.consumeTurnstileToken(), null)
    result.current.setTurnstileToken('second')
    assert.equal(result.current.consumeTurnstileToken(), 'second')
  })
  assert.equal(result.current.challengeId, 2)
  client.clear()
})
