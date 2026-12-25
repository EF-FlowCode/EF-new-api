import { lazy, type ComponentType, type LazyExoticComponent } from 'react'
import { ROLE } from '@/lib/roles'

// eflow: 管理后台唯一的「对象 → 标签」登记处。
// 侧栏、标签行、Ctrl K、旧网址跳转都从这里生成。每个对象的标签组件放在
// features/admin/objects/<object>/ 下，按需加载。

export type AdminTabKind = 'data' | 'config'

/** 配置标签里的一个分区（原 /system-settings/<area>/<section>），供搜索与旧网址跳转。 */
export type AdminSectionRef = {
  id: string
  titleKey: string
  /** 原 /system-settings/<area>/<section>，旧网址按它跳到这里 */
  legacy?: { area: string; section: string }
  keywords?: string[]
}

export type AdminTabDef = {
  id: string
  titleKey: string
  kind: AdminTabKind
  minRole: number
  component: LazyExoticComponent<ComponentType>
  /** 配置标签里的分区（多个时标签内显示分区切换，用 ?section= 选） */
  sections?: AdminSectionRef[]
  keywords?: string[]
  /** 仅在满足条件时显示（如 io.net 部署） */
  hidden?: (ctx: AdminTabContext) => boolean
}

export type AdminTabContext = { status: Record<string, unknown> | null }

export type AdminObjectDef = {
  id: string
  titleKey: string
  descriptionKey: string
  icon: string
  tabs: AdminTabDef[]
}

const L = (loader: () => Promise<{ default: ComponentType }>) => lazy(loader)

export const ADMIN_OBJECTS: AdminObjectDef[] = [
  {
    id: 'overview',
    titleKey: 'Overview',
    descriptionKey: 'Site-wide status and things that need your attention',
    icon: 'activity',
    tabs: [
      {
        id: 'site',
        titleKey: 'Site overview',
        kind: 'data',
        minRole: ROLE.ADMIN,
        component: L(() => import('./objects/overview/site-tab')),
      },
      {
        id: 'analytics',
        titleKey: 'Data analytics',
        kind: 'data',
        minRole: ROLE.ADMIN,
        component: L(() => import('./objects/overview/analytics-tab')),
        keywords: ['Model Call Analytics', 'User Analytics'],
      },
      {
        id: 'dashboard-settings',
        titleKey: 'Dashboard settings',
        kind: 'config',
        minRole: ROLE.SUPER_ADMIN,
        component: L(() => import('./objects/overview/dashboard-settings-tab')),
        sections: [
          {
            id: 'dashboard',
            titleKey: 'Data Dashboard',
            legacy: { area: 'content', section: 'dashboard' },
          },
        ],
      },
    ],
  },
  {
    id: 'channels',
    titleKey: 'Channels',
    descriptionKey: 'Upstream channels, health checks and routing',
    icon: 'radio',
    tabs: [
      {
        id: 'list',
        titleKey: 'Channels',
        kind: 'data',
        minRole: ROLE.ADMIN,
        component: L(() => import('./objects/channels/list-tab')),
      },
      {
        id: 'health',
        titleKey: 'Tests & auto-disable',
        kind: 'config',
        minRole: ROLE.SUPER_ADMIN,
        component: L(() => import('./objects/channels/health-tab')),
        sections: [
          {
            id: 'monitoring',
            titleKey: 'Monitoring & Alerts',
            legacy: { area: 'integrations', section: 'monitoring' },
            keywords: ['Auto test', 'Auto disable'],
          },
        ],
      },
      {
        id: 'affinity',
        titleKey: 'Channel Affinity',
        kind: 'config',
        minRole: ROLE.SUPER_ADMIN,
        component: L(() => import('./objects/channels/affinity-tab')),
        sections: [
          {
            id: 'channel-affinity',
            titleKey: 'Channel Affinity',
            legacy: { area: 'general', section: 'channel-affinity' },
          },
        ],
      },
      {
        id: 'retry',
        titleKey: 'Retries & timeouts',
        kind: 'config',
        minRole: ROLE.SUPER_ADMIN,
        component: L(() => import('./objects/channels/retry-tab')),
        sections: [
          {
            id: 'runtime-limits',
            titleKey: 'Runtime Limits',
            legacy: { area: 'request-limits', section: 'runtime-limits' },
            keywords: ['Retry Times', 'Timeout'],
          },
        ],
      },
    ],
  },
  {
    id: 'models',
    titleKey: 'Models & pricing',
    descriptionKey: 'Model catalog, prices and model parameters',
    icon: 'box',
    tabs: [
      {
        id: 'list',
        titleKey: 'Models',
        kind: 'data',
        minRole: ROLE.ADMIN,
        component: L(() => import('./objects/models/list-tab')),
      },
      {
        id: 'pricing',
        titleKey: 'Model Pricing',
        kind: 'config',
        minRole: ROLE.SUPER_ADMIN,
        component: L(() => import('./objects/models/pricing-tab')),
        sections: [
          {
            id: 'ratio',
            titleKey: 'Model Pricing',
            legacy: { area: 'models', section: 'ratio' },
            keywords: [
              'Model ratios',
              'Plugin task prices',
              'Tool prices',
              'Upstream price sync',
              'Price',
              'Ratio',
            ],
          },
        ],
      },
      {
        id: 'params',
        titleKey: 'Model parameters',
        kind: 'config',
        minRole: ROLE.SUPER_ADMIN,
        component: L(() => import('./objects/models/params-tab')),
        sections: [
          {
            id: 'global',
            titleKey: 'Global Model Configuration',
            legacy: { area: 'models', section: 'global' },
          },
          {
            id: 'gemini',
            titleKey: 'Gemini',
            legacy: { area: 'models', section: 'gemini' },
          },
          {
            id: 'claude',
            titleKey: 'Claude',
            legacy: { area: 'models', section: 'claude' },
          },
          {
            id: 'grok',
            titleKey: 'Grok',
            legacy: { area: 'models', section: 'grok' },
          },
        ],
      },
      {
        id: 'square',
        titleKey: 'Model square',
        kind: 'config',
        minRole: ROLE.SUPER_ADMIN,
        component: L(() => import('./objects/models/square-tab')),
        keywords: ['Model square order', 'Context window', 'Endpoint'],
      },
      {
        id: 'deployments',
        titleKey: 'Deployments',
        kind: 'data',
        minRole: ROLE.ADMIN,
        component: L(() => import('./objects/models/deployments-tab')),
        sections: [
          {
            id: 'ionet',
            titleKey: 'io.net Deployments',
            legacy: { area: 'integrations', section: 'ionet' },
          },
        ],
      },
    ],
  },
  {
    id: 'users',
    titleKey: 'Users & groups',
    descriptionKey: 'Users, groups, ratios and limits',
    icon: 'users',
    tabs: [
      {
        id: 'list',
        titleKey: 'Users',
        kind: 'data',
        minRole: ROLE.SUPPORT,
        component: L(() => import('./objects/users/list-tab')),
      },
      {
        id: 'groups',
        titleKey: 'Groups & ratios',
        kind: 'config',
        minRole: ROLE.SUPER_ADMIN,
        component: L(() => import('./objects/users/groups-tab')),
        sections: [
          {
            id: 'customer-tiers',
            titleKey: 'Group ratios & customer tiers',
            legacy: { area: 'models', section: 'customer-tiers' },
            keywords: ['Group Ratio', 'Token groups', 'Customer tiers', 'Ratio'],
          },
        ],
      },
      {
        id: 'rate-limit',
        titleKey: 'Rate Limiting',
        kind: 'config',
        minRole: ROLE.SUPER_ADMIN,
        component: L(() => import('./objects/users/rate-limit-tab')),
        sections: [
          {
            id: 'rate-limit',
            titleKey: 'Rate Limiting',
            legacy: { area: 'request-limits', section: 'rate-limit' },
            keywords: ['RPM'],
          },
        ],
      },
      {
        id: 'regions',
        titleKey: 'Web Group Access',
        kind: 'config',
        minRole: ROLE.SUPER_ADMIN,
        component: L(() => import('./objects/users/regions-tab')),
        sections: [
          {
            id: 'web-group-access',
            titleKey: 'Web Group Access',
            legacy: { area: 'integrations', section: 'web-group-access' },
          },
        ],
      },
      {
        id: 'onboarding',
        titleKey: 'New users & invitations',
        kind: 'data',
        minRole: ROLE.ADMIN,
        component: L(() => import('./objects/users/onboarding-tab')),
        sections: [
          {
            id: 'quota',
            titleKey: 'Quota Settings',
            legacy: { area: 'general', section: 'quota' },
            keywords: ['New user quota', 'Referral', 'Invitation Codes'],
          },
        ],
      },
    ],
  },
  {
    id: 'finance',
    titleKey: 'Finance',
    descriptionKey: 'Top-ups, refunds, redemption codes and payments',
    icon: 'receipt',
    tabs: [
      {
        id: 'orders',
        titleKey: 'Topup orders',
        kind: 'data',
        minRole: ROLE.SUPPORT,
        component: L(() => import('./objects/finance/orders-tab')),
      },
      {
        id: 'refunds',
        titleKey: 'Usage refunds',
        kind: 'data',
        minRole: ROLE.SUPER_ADMIN,
        component: L(() => import('./objects/finance/refunds-tab')),
      },
      {
        id: 'redemptions',
        titleKey: 'Redemption Codes',
        kind: 'data',
        minRole: ROLE.ADMIN,
        component: L(() => import('./objects/finance/redemptions-tab')),
      },
      {
        id: 'payment',
        titleKey: 'Payment Gateway',
        kind: 'config',
        minRole: ROLE.SUPER_ADMIN,
        component: L(() => import('./objects/finance/payment-tab')),
        sections: [
          {
            id: 'payment',
            titleKey: 'Payment Gateway',
            legacy: { area: 'integrations', section: 'payment' },
            keywords: ['Stripe', 'Epay', 'Creem', 'Waffo', 'Recharge amount tiers'],
          },
        ],
      },
      {
        id: 'currency',
        titleKey: 'Currency & display',
        kind: 'config',
        minRole: ROLE.SUPER_ADMIN,
        component: L(() => import('./objects/finance/currency-tab')),
        sections: [
          {
            id: 'pricing',
            titleKey: 'Pricing & Display',
            legacy: { area: 'general', section: 'pricing' },
            keywords: ['Exchange rate', 'Currency'],
          },
        ],
      },
    ],
  },
  {
    id: 'tickets',
    titleKey: 'Tickets',
    descriptionKey: 'Support tickets, invoices and refund requests',
    icon: 'headset',
    tabs: [
      {
        id: 'list',
        titleKey: 'Tickets',
        kind: 'data',
        minRole: ROLE.SUPPORT,
        component: L(() => import('./objects/tickets/list-tab')),
      },
      {
        id: 'settings',
        titleKey: 'Assignment & notifications',
        kind: 'config',
        minRole: ROLE.SUPER_ADMIN,
        component: L(() => import('./objects/tickets/settings-tab')),
        sections: [
          {
            id: 'ticket',
            titleKey: 'Ticket System',
            legacy: { area: 'integrations', section: 'ticket' },
          },
        ],
      },
    ],
  },
  {
    id: 'logs',
    titleKey: 'Logs',
    descriptionKey: 'Usage, task and audit records',
    icon: 'file-text',
    tabs: [
      {
        id: 'usage',
        titleKey: 'Usage Logs',
        kind: 'data',
        minRole: ROLE.ADMIN,
        component: L(() => import('./objects/logs/usage-tab')),
      },
      {
        id: 'tasks',
        titleKey: 'Task Logs',
        kind: 'data',
        minRole: ROLE.ADMIN,
        component: L(() => import('./objects/logs/tasks-tab')),
      },
      {
        id: 'audit',
        titleKey: 'Audit Logs',
        kind: 'data',
        minRole: ROLE.ADMIN,
        component: L(() => import('./objects/logs/audit-tab')),
      },
      {
        id: 'settings',
        titleKey: 'Log settings',
        kind: 'config',
        minRole: ROLE.SUPER_ADMIN,
        component: L(() => import('./objects/logs/settings-tab')),
        sections: [
          {
            id: 'logs',
            titleKey: 'Log Maintenance',
            legacy: { area: 'maintenance', section: 'logs' },
          },
        ],
      },
    ],
  },
  {
    id: 'security',
    titleKey: 'Security & risk',
    descriptionKey: 'Abuse detection, moderation and network protection',
    icon: 'shield',
    tabs: [
      {
        id: 'distribution',
        titleKey: 'Distribution detection',
        kind: 'data',
        minRole: ROLE.ADMIN,
        component: L(() => import('./objects/security/distribution-tab')),
      },
      {
        id: 'moderation',
        titleKey: 'Content moderation',
        kind: 'data',
        minRole: ROLE.ADMIN,
        component: L(() => import('./objects/security/moderation-tab')),
        sections: [
          {
            id: 'sensitive-words',
            titleKey: 'Sensitive Words',
            legacy: { area: 'request-limits', section: 'sensitive-words' },
          },
        ],
      },
      {
        id: 'enforcement',
        titleKey: 'Enforcement',
        kind: 'data',
        minRole: ROLE.ADMIN,
        component: L(() => import('./objects/security/enforcement-tab')),
      },
      {
        id: 'network',
        titleKey: 'SSRF Protection',
        kind: 'config',
        minRole: ROLE.SUPER_ADMIN,
        component: L(() => import('./objects/security/network-tab')),
        sections: [
          {
            id: 'ssrf',
            titleKey: 'SSRF Protection',
            legacy: { area: 'request-limits', section: 'ssrf' },
          },
        ],
      },
      {
        id: 'public',
        titleKey: 'Public page access',
        kind: 'config',
        minRole: ROLE.SUPER_ADMIN,
        component: L(() => import('./objects/security/public-tab')),
        sections: [
          {
            id: 'header-navigation',
            titleKey: 'Public page access',
            legacy: { area: 'maintenance', section: 'header-navigation' },
          },
        ],
      },
    ],
  },
  {
    id: 'monitoring',
    titleKey: 'Monitoring',
    descriptionKey: 'Group availability and server performance',
    icon: 'gauge',
    tabs: [
      {
        id: 'groups',
        titleKey: 'Group status',
        kind: 'data',
        minRole: ROLE.ADMIN,
        component: L(() => import('./objects/monitoring/groups-tab')),
      },
      {
        id: 'rules',
        titleKey: 'Statistics rules',
        kind: 'config',
        minRole: ROLE.SUPER_ADMIN,
        component: L(() => import('./objects/monitoring/rules-tab')),
        sections: [
          {
            id: 'group-monitoring',
            titleKey: 'Group Monitoring',
            legacy: { area: 'integrations', section: 'group-monitoring' },
          },
        ],
      },
      {
        id: 'performance',
        titleKey: 'Performance',
        kind: 'config',
        minRole: ROLE.SUPER_ADMIN,
        component: L(() => import('./objects/monitoring/performance-tab')),
        sections: [
          {
            id: 'performance',
            titleKey: 'Performance',
            legacy: { area: 'maintenance', section: 'performance' },
            keywords: ['Disk cache'],
          },
        ],
      },
    ],
  },
  {
    id: 'site',
    titleKey: 'Site',
    descriptionKey: 'Site information, content, login and email',
    icon: 'globe',
    tabs: [
      {
        id: 'info',
        titleKey: 'System Information',
        kind: 'config',
        minRole: ROLE.SUPER_ADMIN,
        component: L(() => import('./objects/site/info-tab')),
        sections: [
          {
            id: 'system-info',
            titleKey: 'System Information',
            legacy: { area: 'general', section: 'system-info' },
            keywords: ['Logo', 'Footer', 'Server address'],
          },
        ],
      },
      {
        id: 'content',
        titleKey: 'Announcements & content',
        kind: 'config',
        minRole: ROLE.SUPER_ADMIN,
        component: L(() => import('./objects/site/content-tab')),
        sections: [
          {
            id: 'notice',
            titleKey: 'System Notice',
            legacy: { area: 'maintenance', section: 'notice' },
          },
          {
            id: 'announcements',
            titleKey: 'Announcements',
            legacy: { area: 'content', section: 'announcements' },
          },
          {
            id: 'api-info',
            titleKey: 'API Addresses',
            legacy: { area: 'content', section: 'api-info' },
          },
          {
            id: 'faq',
            titleKey: 'FAQ',
            legacy: { area: 'content', section: 'faq' },
          },
          {
            id: 'chat',
            titleKey: 'Chat Presets',
            legacy: { area: 'content', section: 'chat' },
          },
        ],
      },
      {
        id: 'sidebar',
        titleKey: 'Sidebar modules',
        kind: 'config',
        minRole: ROLE.SUPER_ADMIN,
        component: L(() => import('./objects/site/sidebar-tab')),
        sections: [
          {
            id: 'sidebar-modules',
            titleKey: 'Sidebar modules',
            legacy: { area: 'maintenance', section: 'sidebar-modules' },
            keywords: ['Task Logs', 'Usage Logs', 'Playground'],
          },
        ],
      },
      {
        id: 'login',
        titleKey: 'Registration & login',
        kind: 'config',
        minRole: ROLE.SUPER_ADMIN,
        component: L(() => import('./objects/site/login-tab')),
        sections: [
          {
            id: 'basic-auth',
            titleKey: 'Basic Authentication',
            legacy: { area: 'auth', section: 'basic-auth' },
          },
          {
            id: 'oauth',
            titleKey: 'OAuth Integrations',
            legacy: { area: 'auth', section: 'oauth' },
            keywords: ['GitHub', 'OIDC', 'Telegram', 'LinuxDO'],
          },
          {
            id: 'custom-oauth',
            titleKey: 'Custom OAuth',
            legacy: { area: 'auth', section: 'custom-oauth' },
          },
          {
            id: 'passkey',
            titleKey: 'Passkey Authentication',
            legacy: { area: 'auth', section: 'passkey' },
          },
          {
            id: 'bot-protection',
            titleKey: 'Bot Protection',
            legacy: { area: 'auth', section: 'bot-protection' },
            keywords: ['Turnstile'],
          },
        ],
      },
      {
        id: 'email',
        titleKey: 'Email delivery',
        kind: 'config',
        minRole: ROLE.SUPER_ADMIN,
        component: L(() => import('./objects/site/email-tab')),
        sections: [
          {
            id: 'email',
            titleKey: 'SMTP Email',
            legacy: { area: 'integrations', section: 'email' },
          },
          {
            id: 'email-templates',
            titleKey: 'Email Templates',
            legacy: { area: 'integrations', section: 'email-templates' },
          },
        ],
      },
      {
        id: 'system',
        titleKey: 'System',
        kind: 'config',
        minRole: ROLE.SUPER_ADMIN,
        component: L(() => import('./objects/site/system-tab')),
        sections: [
          {
            id: 'behavior',
            titleKey: 'System Behavior',
            legacy: { area: 'general', section: 'behavior' },
          },
          {
            id: 'update-checker',
            titleKey: 'System maintenance',
            legacy: { area: 'maintenance', section: 'update-checker' },
          },
          {
            id: 'checkin',
            titleKey: 'Check-in Rewards',
            legacy: { area: 'general', section: 'checkin' },
          },
          {
            id: 'drawing',
            titleKey: 'Drawing',
            legacy: { area: 'content', section: 'drawing' },
            keywords: ['Midjourney'],
          },
          {
            id: 'uptime-kuma',
            titleKey: 'Uptime Kuma',
            legacy: { area: 'content', section: 'uptime-kuma' },
          },
          {
            id: 'worker',
            titleKey: 'Worker Proxy',
            legacy: { area: 'integrations', section: 'worker' },
          },
        ],
      },
    ],
  },
]

export function findAdminObject(id: string): AdminObjectDef | undefined {
  return ADMIN_OBJECTS.find((o) => o.id === id)
}

export function findAdminTab(
  objectId: string,
  tabId: string
): { object: AdminObjectDef; tab: AdminTabDef } | undefined {
  const object = findAdminObject(objectId)
  const tab = object?.tabs.find((t) => t.id === tabId)
  return object && tab ? { object, tab } : undefined
}

/** 当前角色看得到的标签 */
export function visibleTabs(
  object: AdminObjectDef,
  role: number,
  ctx: AdminTabContext = { status: null }
): AdminTabDef[] {
  return object.tabs.filter(
    (tab) => role >= tab.minRole && !(tab.hidden?.(ctx) ?? false)
  )
}

/** 当前角色看得到的对象（至少一个标签可见） */
export function visibleObjects(
  role: number,
  ctx: AdminTabContext = { status: null }
): AdminObjectDef[] {
  return ADMIN_OBJECTS.filter((o) => visibleTabs(o, role, ctx).length > 0)
}

export function adminTabPath(objectId: string, tabId: string): string {
  return `/admin/${objectId}/${tabId}`
}

/** 原 /system-settings/<area>/<section> → 新地址（含 ?section=） */
export function legacySettingsTarget(
  area: string,
  section: string
): { to: string; section?: string } | undefined {
  for (const object of ADMIN_OBJECTS) {
    for (const tab of object.tabs) {
      const hit = tab.sections?.find(
        (s) => s.legacy?.area === area && s.legacy?.section === section
      )
      if (hit) {
        return {
          to: adminTabPath(object.id, tab.id),
          section: (tab.sections?.length ?? 0) > 1 ? hit.id : undefined,
        }
      }
    }
  }
  return undefined
}

/** 旧设置分区 → TanStack redirect() 直接可用的参数化目标；缺省回落到 fallbackObject */
export function legacySettingsRedirect(
  area: string,
  section: string | undefined,
  _fallbackObject: string,
  _fallbackTab: string
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
): any {
  const target =
    section !== undefined
      ? legacySettingsTarget(area, section)
      : legacySettingsTarget(area, firstSectionOf(area) ?? '')
  if (target) {
    const parts = target.to.split('/')
    const object = parts[2]
    const tab = parts[3]
    return {
      to: '/admin/$object/$tab',
      params: { object, tab },
      search: target.section ? { section: target.section } : {},
    }
  }
  return { to: '/admin' }
}

function firstSectionOf(area: string): string | undefined {
  for (const object of ADMIN_OBJECTS) {
    for (const tab of object.tabs) {
      const hit = tab.sections?.find((s) => s.legacy?.area === area)
      if (hit) return hit.legacy!.section
    }
  }
  return undefined
}

export type AdminSearchEntry = {
  object: AdminObjectDef
  tab: AdminTabDef
  section?: AdminSectionRef
  titleKey: string
  terms: string[]
}

/** Ctrl K 用：对象、标签、每个配置分区各一条，terms 为未翻译的 key */
export function adminSearchEntries(
  role: number,
  ctx: AdminTabContext = { status: null }
): AdminSearchEntry[] {
  const out: AdminSearchEntry[] = []
  for (const object of visibleObjects(role, ctx)) {
    for (const tab of visibleTabs(object, role, ctx)) {
      out.push({
        object,
        tab,
        titleKey: tab.titleKey,
        terms: [tab.titleKey, object.titleKey, ...(tab.keywords ?? [])],
      })
      if ((tab.sections?.length ?? 0) > 1 || tab.sections?.[0]?.titleKey !== tab.titleKey) {
        for (const section of tab.sections ?? []) {
          out.push({
            object,
            tab,
            section,
            titleKey: section.titleKey,
            terms: [section.titleKey, tab.titleKey, object.titleKey, ...(section.keywords ?? [])],
          })
        }
      }
    }
  }
  return out
}
