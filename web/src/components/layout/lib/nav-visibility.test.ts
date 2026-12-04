import assert from 'node:assert/strict'
import { test } from 'node:test'
import { ROLE } from '@/lib/roles'
import type { NavGroup } from '../types'
import { filterNavGroupsByRole, filterNavGroupsForGuest } from './nav-visibility'

const groups: NavGroup[] = [
  {
    id: 'system',
    title: 'System',
    items: [
      { title: 'Channels', url: '/channels', minRole: ROLE.ADMIN },
      {
        title: 'Settings',
        url: '/system-settings/site',
        minRole: ROLE.SUPER_ADMIN,
      },
      {
        title: 'Security',
        items: [
          { title: 'Risk', url: '/risk', minRole: ROLE.SUPER_ADMIN },
          { title: 'Tickets', url: '/tickets-admin', minRole: ROLE.SUPPORT },
        ],
      },
    ],
  },
  {
    id: 'resource',
    title: 'Resources',
    items: [
      { title: 'Pricing', url: '/pricing' },
      { title: 'Keys', url: '/keys' },
      { title: 'Docs', url: 'https://docs.example', external: true },
    ],
  },
]

function urls(result: NavGroup[]): string[] {
  return result.flatMap((group) =>
    group.items.flatMap((item) =>
      'items' in item && item.items
        ? item.items.map((sub) => String(sub.url))
        : 'url' in item && item.url
          ? [String(item.url)]
          : []
    )
  )
}

test('non-root admins do not see root-only pages', () => {
  const visible = urls(filterNavGroupsByRole(groups, ROLE.ADMIN))
  assert.deepEqual(visible, [
    '/channels',
    '/tickets-admin',
    '/pricing',
    '/keys',
    'https://docs.example',
  ])
})

test('regular users only see pages without a role floor', () => {
  const result = filterNavGroupsByRole(groups, 1)
  assert.deepEqual(
    result.map((group) => group.id),
    ['resource']
  )
})

test('root sees every page', () => {
  assert.equal(urls(filterNavGroupsByRole(groups, ROLE.SUPER_ADMIN)).length, 7)
})

test('guests only see public pages and external links', () => {
  assert.deepEqual(urls(filterNavGroupsForGuest(groups)), [
    '/pricing',
    'https://docs.example',
  ])
})
