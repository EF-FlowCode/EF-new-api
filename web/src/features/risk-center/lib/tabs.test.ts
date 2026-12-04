import assert from 'node:assert/strict'
import { test } from 'node:test'
import {
  RISK_TABS,
  RISK_VIEW_IDS,
  RISK_VIEWS,
  resolveRiskTab,
  resolveRiskView,
  riskTabSearchValue,
  riskViewSearchValue,
} from './tabs'

test('unknown or missing tab and view fall back to the defaults', () => {
  assert.equal(resolveRiskTab(undefined), 'distribution')
  assert.equal(resolveRiskTab('nope'), 'distribution')
  assert.equal(resolveRiskTab('moderation'), 'moderation')

  assert.equal(resolveRiskView('distribution', undefined), 'rules')
  assert.equal(resolveRiskView('moderation', undefined), 'config')
  assert.equal(resolveRiskView('enforcement', 'counters'), 'counters')
  // subjects 只属于分发检测，带到别的标签下不生效
  assert.equal(resolveRiskView('moderation', 'subjects'), 'config')
})

test('default tab and view are left out of the URL', () => {
  assert.equal(riskTabSearchValue('distribution'), undefined)
  assert.equal(riskTabSearchValue('enforcement'), 'enforcement')
  assert.equal(riskViewSearchValue('distribution', 'rules'), undefined)
  assert.equal(riskViewSearchValue('distribution', 'subjects'), 'subjects')
  assert.equal(riskViewSearchValue('enforcement', 'debug'), undefined)
})

test('the route schema accepts every view of every tab', () => {
  const ids = new Set<string>(RISK_VIEW_IDS)
  for (const tab of RISK_TABS) {
    for (const view of RISK_VIEWS[tab]) assert.ok(ids.has(view), view)
  }
})
