import assert from 'node:assert/strict'
import { test } from 'node:test'
import type { NavGroup } from '@/components/layout/types'
import {
  filterNavGroupsBySidebarConfig,
  isSidebarModuleAllowedByAdmin,
  parseSidebarConfig,
} from './use-sidebar-config'

function urls(groups: NavGroup[]): string[] {
  return groups.flatMap((group) =>
    group.items.flatMap((item) =>
      'url' in item && item.url ? [String(item.url)] : []
    )
  )
}

test('管理员未配置时全部模块放行', () => {
  const config = parseSidebarConfig('')
  assert.equal(
    isSidebarModuleAllowedByAdmin(config, 'chat', 'playground'),
    true
  )
  assert.equal(isSidebarModuleAllowedByAdmin(config, 'personal', 'topup'), true)
})

test('管理员关掉的区域或模块不放行，缺省模块按默认放行', () => {
  const config = parseSidebarConfig(
    JSON.stringify({
      chat: { enabled: false, playground: true, chat: true },
      console: { enabled: true, midjourney: false },
    })
  )
  assert.equal(
    isSidebarModuleAllowedByAdmin(config, 'chat', 'playground'),
    false
  )
  assert.equal(
    isSidebarModuleAllowedByAdmin(config, 'console', 'midjourney'),
    false
  )
  assert.equal(isSidebarModuleAllowedByAdmin(config, 'console', 'log'), true)
  assert.equal(isSidebarModuleAllowedByAdmin(config, 'unknown', 'x'), false)
})

test('库里遗留的“管理员区域”段被丢弃，不再隐藏管理端入口，用户侧开关照常生效', () => {
  const config = parseSidebarConfig(
    JSON.stringify({
      console: { enabled: true, token: false },
      admin: { enabled: false, channel: false, user: false, setting: false },
    })
  )
  assert.equal('admin' in config, false)

  const groups: NavGroup[] = [
    {
      id: 'gateway',
      title: 'Gateway',
      items: [
        { title: 'Channels', url: '/channels' },
        { title: 'Models', url: '/models/metadata' },
        { title: 'Users', url: '/users' },
        { title: 'Settings', url: '/system-settings/general/system-info' },
      ],
    },
    {
      id: 'general',
      title: 'General',
      items: [
        { title: 'API Keys', url: '/keys' },
        { title: 'Usage Logs', url: '/usage-logs/common' },
      ],
    },
  ]
  // 用户侧的个人配置里也可能带着 admin 段（后端按角色生成默认值），同样不影响管理端入口
  const userConfig = { admin: { enabled: false, channel: false } }
  assert.deepEqual(
    urls(filterNavGroupsBySidebarConfig(groups, config, userConfig)),
    [
      '/channels',
      '/models/metadata',
      '/users',
      '/system-settings/general/system-info',
      '/usage-logs/common',
    ]
  )
})
