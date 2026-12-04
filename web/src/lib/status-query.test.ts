import { QueryClient } from '@tanstack/react-query'
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { createStatusQueryFn, statusQueryOptions } from './status-query'

function setup() {
  let calls = 0
  let release: () => void = () => {}
  const gate = new Promise<void>((resolve) => {
    release = resolve
  })
  const options = {
    ...statusQueryOptions,
    queryFn: createStatusQueryFn(async () => {
      calls += 1
      await gate
      return { system_name: 'E-FlowCode' }
    }),
  }
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  return { client, options, release, calls: () => calls }
}

test('并发读取 /api/status 只发一次请求，缓存新鲜时不再请求', async () => {
  const { client, options, release, calls } = setup()
  const pending = [
    client.fetchQuery(options),
    client.fetchQuery(options),
    client.fetchQuery(options),
  ]
  release()
  const results = await Promise.all(pending)
  assert.equal(calls(), 1)
  assert.ok(results.every((s) => s?.system_name === 'E-FlowCode'))

  await client.fetchQuery(options)
  assert.equal(calls(), 1)
  client.clear()
})
