import assert from 'node:assert/strict'
import { test } from 'node:test'
import { isPublicPath, shouldRenderAuthenticatedShell } from './public-paths'

test('public prefixes match the page and its children only', () => {
  assert.equal(isPublicPath('/pricing'), true)
  assert.equal(isPublicPath('/group-monitoring/detail'), true)
  assert.equal(isPublicPath('/leaderboard'), true)
  assert.equal(isPublicPath('/pricingx'), false)
  assert.equal(isPublicPath('/dashboard'), false)
})

test('signed-out shell unmounts private pages but keeps public pages', () => {
  assert.equal(shouldRenderAuthenticatedShell(true, '/dashboard'), true)
  assert.equal(shouldRenderAuthenticatedShell(false, '/dashboard'), false)
  assert.equal(shouldRenderAuthenticatedShell(false, '/keys'), false)
  assert.equal(shouldRenderAuthenticatedShell(false, '/pricing'), true)
})
