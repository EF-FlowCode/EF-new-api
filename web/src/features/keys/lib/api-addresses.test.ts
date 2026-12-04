import assert from 'node:assert/strict'
import { test } from 'node:test'
import { resolveApiAddresses } from './api-addresses'

const t = (key: string) => key

test('优先列出后台配置的 API 地址，跳过空地址', () => {
  const items = [
    { url: 'https://api.example.com', route: '主线路', description: '国内' },
    { url: '  ', route: '空' },
  ]
  assert.deepEqual(
    resolveApiAddresses({
      items,
      serverAddress: 'https://ignored.example.com',
      origin: 'https://site.example.com',
      t,
    }),
    [items[0]]
  )
})

test('未配置 API 地址时回退到服务器地址，再回退到当前域名', () => {
  assert.deepEqual(
    resolveApiAddresses({
      items: [],
      serverAddress: ' https://server.example.com ',
      origin: 'https://site.example.com',
      t,
    }),
    [{ url: 'https://server.example.com', route: 'Default API address' }]
  )
  assert.deepEqual(
    resolveApiAddresses({
      items: [],
      serverAddress: undefined,
      origin: 'https://site.example.com',
      t,
    }),
    [{ url: 'https://site.example.com', route: 'Current domain' }]
  )
})
