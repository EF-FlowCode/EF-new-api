import type { TFunction } from 'i18next'
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { ROLE } from '@/lib/roles'
import { filterNavGroupsByRole } from '../lib/nav-visibility'
import { classifyPath } from '../lib/workspace-resolution'
import type { NavGroup } from '../types'
import {
  ADMIN_SETTINGS_DOMAINS,
  allSettingsPages,
  findPageOf,
  getAllSettingsSectionUrls,
  getDomainTabItems,
  getSystemSettingsLandingUrl,
  pageSectionUrls,
  pageUrl,
  searchSettingsSections,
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

test('管理端菜单有 10 个对象入口，对应 10 个 admin 对象', () => {
  assert.equal(groups.length, 1)
  assert.equal(groups[0].id, 'admin')
  assert.equal(all.length, 10)
  for (const entry of all) {
    assert.ok(entry.url.startsWith('/admin/'), entry.url)
    assert.notEqual(entry.minRole, undefined, entry.url)
  }
})

test('管理端所有入口路径都在管理工作区', () => {
  for (const entry of all) {
    assert.equal(classifyPath(entry.url), 'admin', entry.url)
  }
})

test('客服只看到 users/tickets/finance 相关对象', () => {
  const visible = entries(filterNavGroupsByRole(groups, ROLE.SUPPORT)).map(
    (e) => e.url.split('/')[2]
  )
  for (const id of visible) {
    assert.ok(
      ['users', 'tickets', 'finance', 'logs'].includes(id),
      `unexpected: ${id}`
    )
  }
})

test('超级管理员能看到全部 10 个对象', () => {
  const visible = entries(filterNavGroupsByRole(groups, ROLE.SUPER_ADMIN))
  assert.equal(visible.length, all.length)
})

test('普通用户看不到任何管理端对象', () => {
  assert.equal(
    entries(filterNavGroupsByRole(groups, ROLE.USER)).length,
    0
  )
})

test('设置中心落到 /admin/site/info，不再是旧 /system-settings 路径', () => {
  assert.equal(getSystemSettingsLandingUrl(), '/admin/site/info')
})

test('旧设置分区 URL 仍可枚举（供重定向用），每个分区只归一个页面', () => {
  const sectionUrls = getAllSettingsSectionUrls()
  assert.equal(new Set(sectionUrls).size, sectionUrls.length)
  assert.ok(sectionUrls.length >= 40, `${sectionUrls.length} sections`)
  for (const domain of ADMIN_SETTINGS_DOMAINS) {
    assert.ok(domain.pages.length > 0, domain.id)
    for (const page of domain.pages) {
      assert.ok(page.sections.length > 0, page.id)
      assert.ok(page.titleKey, page.id)
    }
  }
  const pages = allSettingsPages()
  assert.equal(new Set(pages.map(({ page }) => page.id)).size, pages.length)
  assert.ok(pages.length <= 22, `${pages.length} pages`)
})

test('页面顶部页签：同页分区才出现，单分区页面没有页签', () => {
  assert.deepEqual(
    getDomainTabItems(t, 'auth', 'passkey').map((item) => item.id),
    [
      'auth/basic-auth',
      'auth/oauth',
      'auth/custom-oauth',
      'auth/passkey',
      'auth/bot-protection',
    ]
  )
  assert.equal(getDomainTabItems(t, 'models', 'ratio').length, 1)
  assert.deepEqual(getDomainTabItems(t, 'models', 'nope'), [])
  assert.equal(findPageOf('maintenance', 'logs')?.page.id, 'maintenance')
})

test('设置搜索按分区名、页面名、领域名和关键词匹配，不区分大小写', () => {
  const urls = (q: string) => searchSettingsSections(t, q).map((r) => r.url)
  assert.deepEqual(urls(''), [])
  assert.deepEqual(urls('  '), [])
  assert.ok(urls('smtp').includes('/system-settings/integrations/email'))
  assert.ok(
    urls('task logs').includes('/system-settings/maintenance/sidebar-modules')
  )
  assert.ok(urls('midjourney').includes('/system-settings/content/drawing'))
  assert.ok(
    urls('group ratio').includes('/system-settings/models/customer-tiers')
  )
  assert.ok(urls('ratio').includes('/system-settings/models/ratio'))
  assert.ok(urls('ratio').includes('/system-settings/models/customer-tiers'))
  assert.equal(urls('Registration & login').length, 5)
  const zh = ((key: string) =>
    key === 'Sidebar modules' ? '侧边栏模块' : key) as unknown as TFunction
  assert.deepEqual(
    searchSettingsSections(zh, '侧边栏').map((r) => r.url),
    ['/system-settings/maintenance/sidebar-modules']
  )
})

test('分类：相关分区合成一页，未用功能单独一页放最后', () => {
  const page = (id: string) =>
    allSettingsPages()
      .find(({ page }) => page.id === id)
      ?.page.sections.map((section) => `${section.area}/${section.section}`) ??
    []

  assert.deepEqual(page('announcements'), [
    'content/announcements',
    'maintenance/notice',
  ])
  assert.deepEqual(page('login'), [
    'auth/basic-auth',
    'auth/oauth',
    'auth/custom-oauth',
    'auth/passkey',
    'auth/bot-protection',
  ])
  assert.deepEqual(page('model-params'), [
    'models/global',
    'models/gemini',
    'models/claude',
    'models/grok',
  ])
  assert.deepEqual(page('email'), [
    'integrations/email',
    'integrations/email-templates',
  ])
  assert.deepEqual(page('page-visibility'), [
    'maintenance/sidebar-modules',
    'maintenance/header-navigation',
  ])
  assert.deepEqual(page('channel-scheduling'), [
    'general/channel-affinity',
    'integrations/monitoring',
  ])
  assert.deepEqual(page('model-pricing'), ['models/ratio'])
  assert.deepEqual(page('customer-tiers'), ['models/customer-tiers'])
  assert.deepEqual(page('unused').sort(), [
    'content/drawing',
    'content/uptime-kuma',
    'general/checkin',
    'integrations/ionet',
    'integrations/worker',
  ])
  assert.deepEqual(
    ADMIN_SETTINGS_DOMAINS.filter((item) => item.inactive).map((d) => d.id),
    ['inactive']
  )
  assert.equal(ADMIN_SETTINGS_DOMAINS.at(-1)?.id, 'inactive')
  assert.equal(
    getAllSettingsSectionUrls().some((url) => url.endsWith('/usage-refunds')),
    false
  )
})

test('pageSectionUrls 返回该页所有分区的 URL', () => {
  const loginPage = allSettingsPages().find(({ page }) => page.id === 'login')
  assert.ok(loginPage)
  const urls = pageSectionUrls(loginPage.page)
  assert.equal(urls.length, 5)
  assert.ok(urls[0].startsWith('/system-settings/auth/'))
  assert.equal(pageUrl(loginPage.page), urls[0])
})
