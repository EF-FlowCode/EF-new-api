import assert from 'node:assert/strict'
import { test } from 'node:test'
import { resolveModelProvider } from './model-provider'

test('uses the server identity without guessing from the request name', () => {
  const data = {
    'my-alias': {
      model_name: 'my-alias',
      vendor_name: '腾讯',
      brand: 'Hunyuan',
      icon: 'Hunyuan.Color',
      icon_candidates: ['Hunyuan.Color'],
    },
  }
  assert.deepEqual(resolveModelProvider('my-alias', data), {
    name: '腾讯',
    label: 'Hunyuan',
    icon: 'Hunyuan.Color',
  })
  assert.equal(resolveModelProvider('hy4flash'), null)
  assert.equal(resolveModelProvider('MY-ALIAS', data), null)
})
