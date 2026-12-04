import type { TFunction } from 'i18next'
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { ROLE } from '@/lib/roles'
import { filterNavGroupsByRole } from '../lib/nav-visibility'
import { classifyPath, getSharedPathMinRole } from '../lib/workspace-resolution'
import type { NavGroup } from '../types'
import {
  ADMIN_SETTINGS_DOMAINS,
  getSystemSettingsLandingUrl,
} from './admin-domains'
import { getSystemSettingsNavGroups } from './system-settings.config'

const t = ((key: string) => key) as unknown as TFunction
const groups = getSystemSettingsNavGroups(t)

type Entry = { group: string; url: string; minRole?: number; active: string[] }

function entries(navGroups: NavGroup[]): Entry[] {
  return navGroups.flatMap((group) =>
    group.items.flatMap((item) =>
      'url' in item && typeof item.url === 'string'
        ? [
            {
              group: group.id ?? group.title,
              url: item.url,
              minRole: item.minRole,
              active: (item.activeUrls ?? []).map(String),
            },
          ]
        : []
    )
  )
}

const all = entries(groups)

test('管理端菜单是七个分组，没有二级折叠，没有只含一项的分组', () => {
  assert.deepEqual(
    groups.map((group) => group.id),
    [
      'insights',
      'gateway',
      'customer',
      'finance',
      'tickets',
      'logs-risk',
      'system',
    ]
  )
  for (const group of groups) {
    assert.ok(group.items.length > 1, group.id)
    for (const item of group.items) {
      assert.equal(typeof item.url, 'string', `${group.id}: ${item.title}`)
      assert.notEqual(item.minRole, undefined, `${group.id}: ${item.title}`)
    }
  }
})

test('管理端菜单里的每个入口都留在管理工作区（管理端专属或共用路径）', () => {
  for (const entry of all) {
    assert.notEqual(
      classifyPath(entry.url, ROLE.SUPER_ADMIN),
      'user',
      entry.url
    )
  }
})

test('共用页面的入口只给看得到全站数据的角色', () => {
  const shared = all.filter(
    (entry) => getSharedPathMinRole(entry.url) !== undefined
  )
  assert.deepEqual(
    shared.map((entry) => entry.url),
    [
      '/dashboard/overview',
      '/dashboard/models',
      '/group-monitoring',
      '/topup-history',
      '/usage-logs/common',
      '/usage-logs/task',
      '/audit-logs',
    ]
  )
  for (const entry of shared) {
    assert.equal(entry.minRole, getSharedPathMinRole(entry.url), entry.url)
  }
})

test('客服只看到用户、充值订单、工单管理；管理员看不到仅超级管理员的入口', () => {
  const visibleTo = (role: number) =>
    entries(filterNavGroupsByRole(groups, role)).map((entry) => entry.url)

  assert.deepEqual(visibleTo(ROLE.SUPPORT), [
    '/users',
    '/topup-history',
    '/admin-tickets',
  ])
  assert.deepEqual(visibleTo(ROLE.FINANCE), visibleTo(ROLE.SUPPORT))
  assert.deepEqual(visibleTo(ROLE.ADMIN), [
    '/dashboard/overview',
    '/dashboard/models',
    '/channels',
    '/models/metadata',
    '/group-monitoring',
    '/users',
    '/invitation-codes',
    '/redemption-codes',
    '/topup-history',
    '/admin-tickets',
    '/usage-logs/common',
    '/usage-logs/task',
    '/audit-logs',
    '/risk-center',
  ])
  assert.equal(visibleTo(ROLE.SUPER_ADMIN).length, all.length)
  assert.deepEqual(visibleTo(ROLE.USER), [])
})

test('系统设置的默认落点是「系统设置」分组的第一项', () => {
  const first = all.find((entry) => entry.group === 'system')
  assert.equal(first?.url, getSystemSettingsLandingUrl())
  assert.equal(
    getSystemSettingsLandingUrl(),
    '/system-settings/content/announcements'
  )
})

test('每个设置分区只归一个领域，并且恰好挂在一个侧栏入口下', () => {
  const sectionUrls = ADMIN_SETTINGS_DOMAINS.flatMap((domain) =>
    domain.sections.map(
      (section) => `/system-settings/${section.area}/${section.section}`
    )
  )
  assert.equal(new Set(sectionUrls).size, sectionUrls.length)
  for (const url of sectionUrls) {
    const owners = all.filter(
      (entry) => entry.url === url || entry.active.includes(url)
    )
    assert.equal(owners.length, 1, url)
  }
})

test('公告和系统公告相邻，公开页面访问归请求安全，批量返还不再是设置分区', () => {
  const domain = (id: string) =>
    ADMIN_SETTINGS_DOMAINS.find((item) => item.id === id)?.sections.map(
      (section) => `${section.area}/${section.section}`
    ) ?? []

  assert.deepEqual(domain('site').slice(0, 2), [
    'content/announcements',
    'maintenance/notice',
  ])
  assert.ok(
    domain('request-security').includes('maintenance/header-navigation')
  )
  assert.ok(!domain('site').includes('maintenance/header-navigation'))
  assert.ok(!domain('system').includes('maintenance/notice'))
  assert.equal(
    ADMIN_SETTINGS_DOMAINS.some((item) =>
      item.sections.some((section) => section.section === 'usage-refunds')
    ),
    false
  )
  assert.equal(
    all.find((entry) => entry.url === '/usage-refunds')?.minRole,
    ROLE.SUPER_ADMIN
  )
})
