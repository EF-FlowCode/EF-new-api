import assert from 'node:assert/strict'
import { test } from 'node:test'
import { categorizeModels, getModelCategory } from './model-categories'

test('groups by resolved vendor and keeps request names and order', () => {
  const data = {
    'first-alias': {
      model_name: 'first-alias',
      vendor_name: '腾讯',
      icon_candidates: [],
    },
    'second-alias': {
      model_name: 'second-alias',
      vendor_name: '腾讯',
      icon_candidates: [],
    },
  }
  assert.equal(getModelCategory('first-alias', data), '腾讯')
  assert.equal(getModelCategory('unknown', data), 'Other')
  assert.deepEqual(
    categorizeModels(['first-alias', 'unknown', 'second-alias'], data),
    { 腾讯: ['first-alias', 'second-alias'], Other: ['unknown'] }
  )
})
