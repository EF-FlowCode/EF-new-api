import assert from 'node:assert/strict'
import { test } from 'node:test'
import { ROLE } from '@/lib/roles'
import {
  classifyPath,
  isAdminOnlyPath,
  resolveWorkspaceId,
  WORKSPACE_IDS,
} from './workspace-resolution'

const ADMIN_WS = WORKSPACE_IDS.SYSTEM_SETTINGS
const USER_WS = WORKSPACE_IDS.DEFAULT

// eflow: 2026-12-19 管理后台重设计后，workspace 判定只看路径：
//   /admin/* → 管理工作区（客服起）；其余 → 默认工作区。
// 旧测试里的 "共用路径沿用记录" / nextRememberedWorkspace / remembered 均已移除。

test('管理端路径固定在管理工作区', () => {
  for (const pathname of [
    '/admin/channels/list',
    '/admin/models/pricing',
    '/admin/users/list',
    '/admin/site/info',
    '/admin/overview/site',
    '/channels',
    '/system-settings/content/announcements',
    '/redemption-codes',
    '/invitation-codes',
    '/admin-tickets/12',
    '/risk-center',
    '/usage-refunds',
  ]) {
    assert.equal(
      resolveWorkspaceId({ pathname, role: ROLE.SUPER_ADMIN }),
      ADMIN_WS,
      pathname
    )
  }
})

test('用户端路径固定在默认工作区', () => {
  for (const pathname of [
    '/keys',
    '/wallet',
    '/tickets',
    '/profile',
    '/playground',
    '/pricing',
    '/my-invitation-codes',
    '/usage-logs/common',
    '/audit-logs',
    '/dashboard/overview',
    '/group-monitoring',
    '/topup-history',
  ]) {
    assert.equal(
      resolveWorkspaceId({ pathname, role: ROLE.ADMIN }),
      USER_WS,
      pathname
    )
  }
})

test('没有管理权限的用户永远是默认工作区', () => {
  for (const role of [ROLE.GUEST, ROLE.USER]) {
    for (const pathname of ['/admin/channels/list', '/usage-logs/common', '/keys']) {
      assert.equal(
        resolveWorkspaceId({ pathname, role }),
        USER_WS
      )
    }
  }
})

test('路径按整段匹配，不按前缀误判', () => {
  assert.equal(isAdminOnlyPath('/admin/users/list'), true)
  assert.equal(isAdminOnlyPath('/admin/channels/list'), true)
  assert.equal(isAdminOnlyPath('/channels'), true)
  assert.equal(isAdminOnlyPath('/channels/3'), true)
  assert.equal(isAdminOnlyPath('/models'), true)
  assert.equal(isAdminOnlyPath('/usage-logs/common'), false)
  assert.equal(isAdminOnlyPath('/users-export'), false)
  assert.equal(isAdminOnlyPath('/tickets'), false)
  assert.equal(isAdminOnlyPath('/my-invitation-codes'), false)
  assert.equal(classifyPath('/dashboard'), 'user')
  assert.equal(classifyPath('/dashboards'), 'user')
  assert.equal(classifyPath('/topup-history-export'), 'user')
  assert.equal(classifyPath('/admin/site/info'), 'admin')
})
