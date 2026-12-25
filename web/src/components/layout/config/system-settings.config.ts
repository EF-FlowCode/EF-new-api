import { type TFunction } from 'i18next'
import {
  Activity,
  Box,
  FileText,
  Gauge,
  Globe,
  Headset,
  Radio,
  Receipt,
  ShieldAlert,
  Users,
  type LucideIcon,
} from 'lucide-react'
import {
  ADMIN_OBJECTS,
  adminTabPath,
  visibleTabs,
} from '@/features/admin/registry'
import { WORKSPACE_IDS } from '../lib/workspace-resolution'
import { type NavGroup } from '../types'

/**
 * 管理工作区的侧栏。
 *
 * eflow（2026-12-19 重设计）：侧栏只列 10 个对象，没有单独的「设置」；对象与标签的
 * 唯一登记处是 features/admin/registry.tsx。每项落到该对象第一个当前角色可见的标签，
 * activeUrls 覆盖它全部标签。可见性 = 至少一个标签对当前角色可见，minRole 取标签
 * 里最低的那个（nav-visibility 按 minRole 过滤）。
 */
export const WORKSPACE_SYSTEM_SETTINGS_ID = WORKSPACE_IDS.SYSTEM_SETTINGS

const OBJECT_ICONS: Record<string, LucideIcon> = {
  activity: Activity,
  radio: Radio,
  box: Box,
  users: Users,
  receipt: Receipt,
  headset: Headset,
  'file-text': FileText,
  shield: ShieldAlert,
  gauge: Gauge,
  globe: Globe,
}

export function getSystemSettingsNavGroups(
  t: TFunction,
  role = Number.MAX_SAFE_INTEGER
): NavGroup[] {
  return [
    {
      id: 'admin',
      title: t('Admin console'),
      items: ADMIN_OBJECTS.map((object) => {
        const tabs = visibleTabs(object, role)
        const first = tabs[0] ?? object.tabs[0]
        return {
          title: t(object.titleKey),
          url: adminTabPath(object.id, first.id),
          activeUrls: object.tabs.map((tab) => adminTabPath(object.id, tab.id)),
          activePrefix: `/admin/${object.id}`,
          icon: OBJECT_ICONS[object.icon] ?? Activity,
          minRole: Math.min(...object.tabs.map((tab) => tab.minRole)),
          badgeKey: object.id,
        }
      }),
    },
  ]
}
