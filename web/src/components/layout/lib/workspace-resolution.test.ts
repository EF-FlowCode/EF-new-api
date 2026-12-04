import assert from 'node:assert/strict'
import { test } from 'node:test'
import { ROLE } from '@/lib/roles'
import {
  classifyPath,
  isAdminOnlyPath,
  nextRememberedWorkspace,
  resolveWorkspaceId,
  WORKSPACE_IDS,
  type WorkspaceId,
} from './workspace-resolution'

const ADMIN_WS = WORKSPACE_IDS.SYSTEM_SETTINGS
const USER_WS = WORKSPACE_IDS.DEFAULT

/** 模拟一串页面访问：每到一页先判定工作区，再按规则更新记录。 */
function walk(
  role: number,
  pathnames: string[],
  remembered: WorkspaceId | null = null
): WorkspaceId[] {
  let memory = remembered
  return pathnames.map((pathname) => {
    const active = resolveWorkspaceId({ pathname, role, remembered: memory })
    memory = nextRememberedWorkspace({ pathname, role, remembered: memory })
    return active
  })
}

test('管理端专属路径固定在管理工作区，不看记录', () => {
  for (const pathname of [
    '/channels',
    '/models/metadata',
    '/models/deployments',
    '/users',
    '/redemption-codes',
    '/invitation-codes',
    '/admin-tickets/12',
    '/risk-center',
    '/usage-refunds',
    '/system-settings/content/announcements',
  ]) {
    for (const remembered of [null, USER_WS, ADMIN_WS]) {
      assert.equal(
        resolveWorkspaceId({ pathname, role: ROLE.SUPER_ADMIN, remembered }),
        ADMIN_WS,
        pathname
      )
    }
  }
})

test('用户端专属路径固定在默认工作区，即使记录是管理工作区', () => {
  for (const pathname of [
    '/keys',
    '/wallet',
    '/tickets',
    '/profile',
    '/playground',
    '/pricing',
    '/my-invitation-codes',
  ]) {
    assert.equal(
      resolveWorkspaceId({
        pathname,
        role: ROLE.SUPER_ADMIN,
        remembered: ADMIN_WS,
      }),
      USER_WS,
      pathname
    )
  }
})

test('共用路径沿用记录，没有记录时按默认工作区', () => {
  for (const pathname of [
    '/dashboard/overview',
    '/dashboard/models',
    '/usage-logs/common',
    '/usage-logs/task',
    '/audit-logs',
    '/topup-history',
    '/group-monitoring',
  ]) {
    const at = (remembered: WorkspaceId | null) =>
      resolveWorkspaceId({ pathname, role: ROLE.ADMIN, remembered })
    assert.equal(at(ADMIN_WS), ADMIN_WS, pathname)
    assert.equal(at(USER_WS), USER_WS, pathname)
    assert.equal(at(null), USER_WS, pathname)
  }
})

test('没有管理权限的用户永远是默认工作区，也不写记录', () => {
  for (const role of [ROLE.GUEST, ROLE.USER]) {
    for (const pathname of ['/channels', '/usage-logs/common', '/keys']) {
      assert.equal(
        resolveWorkspaceId({ pathname, role, remembered: ADMIN_WS }),
        USER_WS
      )
      assert.equal(
        nextRememberedWorkspace({ pathname, role, remembered: ADMIN_WS }),
        ADMIN_WS
      )
      assert.equal(
        nextRememberedWorkspace({ pathname, role, remembered: null }),
        null
      )
    }
  }
})

test('客服和财务：充值订单是共用页面，日志和看板只算用户端页面', () => {
  for (const role of [ROLE.SUPPORT, ROLE.FINANCE]) {
    assert.equal(classifyPath('/topup-history', role), 'shared')
    assert.equal(classifyPath('/users', role), 'admin')
    for (const pathname of [
      '/usage-logs/common',
      '/audit-logs',
      '/dashboard/overview',
      '/group-monitoring',
    ]) {
      assert.equal(classifyPath(pathname, role), 'user', pathname)
      assert.equal(
        resolveWorkspaceId({ pathname, role, remembered: ADMIN_WS }),
        USER_WS,
        pathname
      )
    }
    assert.equal(
      resolveWorkspaceId({
        pathname: '/topup-history',
        role,
        remembered: ADMIN_WS,
      }),
      ADMIN_WS
    )
  }
})

test('进入专属页面时更新记录，共用页面不改记录', () => {
  const next = (pathname: string, remembered: WorkspaceId | null) =>
    nextRememberedWorkspace({ pathname, role: ROLE.ADMIN, remembered })
  assert.equal(next('/channels', null), ADMIN_WS)
  assert.equal(next('/channels', USER_WS), ADMIN_WS)
  assert.equal(next('/keys', ADMIN_WS), USER_WS)
  assert.equal(next('/usage-logs/common', ADMIN_WS), ADMIN_WS)
  assert.equal(next('/usage-logs/common', USER_WS), USER_WS)
  assert.equal(next('/usage-logs/common', null), null)
})

test('从渠道页去查日志留在管理工作区，回到用户端页面后再看日志是默认工作区', () => {
  assert.deepEqual(
    walk(ROLE.ADMIN, [
      '/channels',
      '/usage-logs/common',
      '/audit-logs',
      '/dashboard/overview',
      '/keys',
      '/usage-logs/common',
      '/topup-history',
    ]),
    [ADMIN_WS, ADMIN_WS, ADMIN_WS, ADMIN_WS, USER_WS, USER_WS, USER_WS]
  )
})

test('直接打开共用页面：没有记录进默认工作区，刷新后沿用已有记录', () => {
  assert.deepEqual(walk(ROLE.ADMIN, ['/usage-logs/common']), [USER_WS])
  assert.deepEqual(walk(ROLE.ADMIN, ['/usage-logs/common'], ADMIN_WS), [
    ADMIN_WS,
  ])
})

test('客服从用户管理进充值订单留在管理工作区，看自己的日志回到默认工作区', () => {
  assert.deepEqual(
    walk(ROLE.SUPPORT, [
      '/users',
      '/topup-history',
      '/usage-logs/common',
      '/topup-history',
    ]),
    [ADMIN_WS, ADMIN_WS, USER_WS, USER_WS]
  )
})

test('路径按整段匹配，不按前缀误判', () => {
  assert.equal(isAdminOnlyPath('/users'), true)
  assert.equal(isAdminOnlyPath('/users/'), true)
  assert.equal(isAdminOnlyPath('/channels/3'), true)
  assert.equal(isAdminOnlyPath('/models'), true)
  assert.equal(isAdminOnlyPath('/usage-logs/common'), false)
  assert.equal(isAdminOnlyPath('/users-export'), false)
  assert.equal(isAdminOnlyPath('/tickets'), false)
  assert.equal(isAdminOnlyPath('/my-invitation-codes'), false)
  assert.equal(classifyPath('/dashboard', ROLE.ADMIN), 'shared')
  assert.equal(classifyPath('/dashboards', ROLE.ADMIN), 'user')
  assert.equal(classifyPath('/topup-history-export', ROLE.ADMIN), 'user')
})
