import type { TFunction } from 'i18next'
import type { SettingsSectionNavItem } from '@/features/system-settings/components/settings-section-tabs'

// eflow: 管理员「设置中心」的分类表（领域 → 页面 → 分区）。
//
// 后端把 43 个设置分区放在 7 个「区」里（general/models/auth/request-limits/
// integrations/content/maintenance），每个分区是独立路由 /system-settings/<area>/<section>，
// 各自保存。这里按站长找设置时的心智重新组织：
//   - 领域：侧栏里的分组标题（站点与内容 / 网关 / 财务 / ……）；
//   - 页面：侧栏里的一项。相关的小分区合成一页（如「注册与登录」= 基础 / OAuth /
//     自定义 OAuth / Passkey / 机器人防护），侧栏从 43 项收到 20 来项；
//   - 分区：页面顶部的页签，每个分区仍是原来的独立 URL 与表单，书签与保存方式不变。
// 进入设置后侧栏整体切成这份分类（见 system-settings.config.ts 的 getSettingsNavGroups），
// 页面内不再另放一列导航。线上没在用的功能（签到 / 绘图 / Uptime Kuma / Worker /
// io.net）收在最后的「未使用的功能」页里，代码与后端都保留。
// titleKey 复用已有 i18n 键；keywords 是额外的搜索词（英文 key 会被翻译）。

export type DomainSection = {
  area: string
  section: string
  titleKey: string
  keywords?: string[]
}
export type SettingsPageDef = {
  id: string
  titleKey: string
  /** 第一个分区是该页的落地分区 */
  sections: DomainSection[]
}
export type AdminSettingsDomain = {
  id: string
  titleKey: string
  pages: SettingsPageDef[]
  /** 线上没在用的功能 */
  inactive?: boolean
}

export const ADMIN_SETTINGS_DOMAINS: AdminSettingsDomain[] = [
  {
    id: 'site',
    titleKey: 'Site & Content',
    pages: [
      {
        id: 'announcements',
        titleKey: 'Announcements & notices',
        sections: [
          {
            area: 'content',
            section: 'announcements',
            titleKey: 'Announcements',
          },
          // 选项 Notice（全站横幅公告）只在这一个分区编辑
          {
            area: 'maintenance',
            section: 'notice',
            titleKey: 'System Notice',
          },
        ],
      },
      {
        id: 'console-content',
        titleKey: 'Console content',
        sections: [
          { area: 'content', section: 'api-info', titleKey: 'API Addresses' },
          { area: 'content', section: 'faq', titleKey: 'FAQ' },
          { area: 'content', section: 'chat', titleKey: 'Chat Presets' },
        ],
      },
      {
        id: 'site-info',
        titleKey: 'System Information',
        sections: [
          {
            area: 'general',
            section: 'system-info',
            titleKey: 'System Information',
            keywords: ['Logo', 'Footer'],
          },
        ],
      },
      {
        id: 'page-visibility',
        titleKey: 'Page visibility',
        sections: [
          {
            // 普通用户侧栏显示哪些页面（如「任务日志」）由这里决定
            area: 'maintenance',
            section: 'sidebar-modules',
            titleKey: 'Sidebar modules',
            keywords: ['Task Logs', 'Usage Logs', 'Playground'],
          },
          {
            // 选项 HeaderNavModules。名字是上游的“顶部导航”，但后端
            // middleware/header_nav.go 还按它决定公开页面（如模型广场）的接口是否启用、
            // 是否要求登录，所以和侧边栏模块一起放在「页面可见性」。
            area: 'maintenance',
            section: 'header-navigation',
            titleKey: 'Public page access',
          },
        ],
      },
    ],
  },
  {
    id: 'gateway',
    titleKey: 'Gateway',
    pages: [
      {
        id: 'model-pricing',
        titleKey: 'Model Pricing',
        sections: [
          {
            area: 'models',
            section: 'ratio',
            titleKey: 'Model Pricing',
            keywords: [
              'Model ratios',
              'Plugin task prices',
              'Pricing Ratios',
              'Price',
              'Ratio',
            ],
          },
        ],
      },
      {
        id: 'channel-scheduling',
        titleKey: 'Channel scheduling & alerts',
        sections: [
          {
            area: 'general',
            section: 'channel-affinity',
            titleKey: 'Channel Affinity',
          },
          {
            // 渠道自动禁用 / 余额告警是渠道的事，不归“集成”
            area: 'integrations',
            section: 'monitoring',
            titleKey: 'Monitoring & Alerts',
            keywords: ['Channels'],
          },
        ],
      },
      {
        id: 'model-params',
        titleKey: 'Model parameters',
        sections: [
          {
            area: 'models',
            section: 'global',
            titleKey: 'Global Model Configuration',
          },
          { area: 'models', section: 'gemini', titleKey: 'Gemini' },
          { area: 'models', section: 'claude', titleKey: 'Claude' },
          { area: 'models', section: 'grok', titleKey: 'Grok' },
        ],
      },
    ],
  },
  {
    id: 'finance',
    titleKey: 'Finance',
    pages: [
      {
        id: 'customer-tiers',
        titleKey: 'Group ratios & customer tiers',
        sections: [
          {
            // 分组倍率（API 密钥分组基础倍率）、客户等级专属倍率、可选分组都在这里
            area: 'models',
            section: 'customer-tiers',
            titleKey: 'Customer tiers & discounts',
            keywords: ['Group Ratio', 'Token groups', 'Ratio'],
          },
        ],
      },
      {
        id: 'payment',
        titleKey: 'Payment Gateway',
        sections: [
          {
            area: 'integrations',
            section: 'payment',
            titleKey: 'Payment Gateway',
          },
        ],
      },
      {
        id: 'quota-display',
        titleKey: 'Quota & display',
        sections: [
          { area: 'general', section: 'quota', titleKey: 'Quota Settings' },
          {
            area: 'general',
            section: 'pricing',
            titleKey: 'Pricing & Display',
          },
        ],
      },
    ],
  },
  {
    id: 'tickets-email',
    titleKey: 'Tickets & Email',
    pages: [
      {
        id: 'ticket',
        titleKey: 'Ticket System',
        sections: [
          {
            area: 'integrations',
            section: 'ticket',
            titleKey: 'Ticket System',
          },
        ],
      },
      {
        id: 'email',
        titleKey: 'Email delivery',
        sections: [
          { area: 'integrations', section: 'email', titleKey: 'SMTP Email' },
          {
            area: 'integrations',
            section: 'email-templates',
            titleKey: 'Email Templates',
          },
        ],
      },
    ],
  },
  {
    id: 'security',
    titleKey: 'Security',
    pages: [
      {
        id: 'login',
        titleKey: 'Registration & login',
        sections: [
          {
            area: 'auth',
            section: 'basic-auth',
            titleKey: 'Basic Authentication',
          },
          { area: 'auth', section: 'oauth', titleKey: 'OAuth Integrations' },
          { area: 'auth', section: 'custom-oauth', titleKey: 'Custom OAuth' },
          {
            area: 'auth',
            section: 'passkey',
            titleKey: 'Passkey Authentication',
          },
          {
            area: 'auth',
            section: 'bot-protection',
            titleKey: 'Bot Protection',
          },
        ],
      },
      {
        id: 'request-limits',
        titleKey: 'Request limits',
        sections: [
          {
            area: 'request-limits',
            section: 'rate-limit',
            titleKey: 'Rate Limiting',
          },
          {
            area: 'request-limits',
            section: 'runtime-limits',
            titleKey: 'Runtime Limits',
          },
        ],
      },
      {
        id: 'content-network',
        titleKey: 'Content & network security',
        sections: [
          {
            area: 'request-limits',
            section: 'sensitive-words',
            titleKey: 'Sensitive Words',
          },
          {
            area: 'request-limits',
            section: 'ssrf',
            titleKey: 'SSRF Protection',
          },
        ],
      },
      {
        id: 'web-group-access',
        titleKey: 'Web Group Access',
        sections: [
          {
            area: 'integrations',
            section: 'web-group-access',
            titleKey: 'Web Group Access',
          },
        ],
      },
    ],
  },
  {
    id: 'ops',
    titleKey: 'Monitoring & Ops',
    pages: [
      {
        id: 'group-monitoring',
        titleKey: 'Group Monitoring',
        sections: [
          {
            // 分组监控页（/group-monitoring）的统计口径设置
            area: 'integrations',
            section: 'group-monitoring',
            titleKey: 'Group Monitoring',
          },
        ],
      },
      {
        id: 'dashboard',
        titleKey: 'Data Dashboard',
        sections: [
          {
            area: 'content',
            section: 'dashboard',
            titleKey: 'Data Dashboard',
          },
        ],
      },
      {
        id: 'maintenance',
        titleKey: 'System maintenance',
        sections: [
          {
            area: 'maintenance',
            section: 'update-checker',
            titleKey: 'System maintenance',
          },
          {
            area: 'maintenance',
            section: 'logs',
            titleKey: 'Log Maintenance',
          },
          {
            area: 'maintenance',
            section: 'performance',
            titleKey: 'Performance',
          },
        ],
      },
      {
        id: 'behavior',
        titleKey: 'System Behavior',
        sections: [
          { area: 'general', section: 'behavior', titleKey: 'System Behavior' },
        ],
      },
    ],
  },
  {
    id: 'inactive',
    titleKey: 'Other',
    inactive: true,
    pages: [
      {
        id: 'unused',
        titleKey: 'Unused features',
        sections: [
          {
            area: 'general',
            section: 'checkin',
            titleKey: 'Check-in Rewards',
          },
          {
            area: 'content',
            section: 'drawing',
            titleKey: 'Drawing',
            keywords: ['Midjourney'],
          },
          {
            area: 'content',
            section: 'uptime-kuma',
            titleKey: 'Uptime Kuma',
          },
          {
            area: 'integrations',
            section: 'worker',
            titleKey: 'Worker Proxy',
          },
          {
            area: 'integrations',
            section: 'ionet',
            titleKey: 'io.net Deployments',
          },
        ],
      },
    ],
  },
]

export function sectionUrl(s: Pick<DomainSection, 'area' | 'section'>): string {
  return `/system-settings/${s.area}/${s.section}`
}

function sameSection(s: DomainSection, area: string, section: string) {
  return s.area === area && s.section === section
}

/** 全部页面（按侧栏顺序），附所属领域 */
export function allSettingsPages(): Array<{
  domain: AdminSettingsDomain
  page: SettingsPageDef
}> {
  return ADMIN_SETTINGS_DOMAINS.flatMap((domain) =>
    domain.pages.map((page) => ({ domain, page }))
  )
}

/** 找出某个 (area, section) 所在的页面与领域 */
export function findPageOf(
  area: string,
  section: string
): { domain: AdminSettingsDomain; page: SettingsPageDef } | undefined {
  return allSettingsPages().find(({ page }) =>
    page.sections.some((s) => sameSection(s, area, section))
  )
}

/**
 * 页面顶部的页签：当前分区所在页面的全部分区（只有一个分区时组件不显示页签）。
 * id 用 `area/section` 保证跨区唯一。
 */
export function getDomainTabItems(
  t: TFunction,
  area: string,
  section: string
): SettingsSectionNavItem[] {
  const found = findPageOf(area, section)
  if (!found) return []
  return found.page.sections.map((s) => ({
    id: `${s.area}/${s.section}`,
    title: t(s.titleKey),
    url: sectionUrl(s),
  }))
}

/** 页面的落地 URL（第一个分区） */
export function pageUrl(page: SettingsPageDef): string {
  return sectionUrl(page.sections[0])
}

/** 页面全部分区的 URL（侧栏这一项的高亮范围） */
export function pageSectionUrls(page: SettingsPageDef): string[] {
  return page.sections.map(sectionUrl)
}

/** 全部设置分区的 URL */
export function getAllSettingsSectionUrls(): string[] {
  return allSettingsPages().flatMap(({ page }) => pageSectionUrls(page))
}

/**
 * 头像菜单「系统设置」入口：设置中心已并入管理后台，落到站点信息页。
 */
export function getSystemSettingsLandingUrl(): string {
  return '/admin/site/info'
}

export type SettingsSearchEntry = {
  domainId: string
  page: SettingsPageDef
  section: DomainSection
  url: string
}

/**
 * 设置搜索：按分区名、页面名、领域名、额外关键词（均取当前语言译文，也认英文原文）
 * 匹配，不区分大小写；空查询返回空。
 */
export function searchSettingsSections(
  t: TFunction,
  query: string
): SettingsSearchEntry[] {
  const q = query.trim().toLowerCase()
  if (!q) return []
  const out: SettingsSearchEntry[] = []
  for (const { domain, page } of allSettingsPages()) {
    for (const section of page.sections) {
      const terms = [
        section.titleKey,
        page.titleKey,
        domain.titleKey,
        ...(section.keywords ?? []),
      ]
      const haystack = terms
        .flatMap((term) => [term, t(term)])
        .join('\n')
        .toLowerCase()
      if (haystack.includes(q)) {
        out.push({
          domainId: domain.id,
          page,
          section,
          url: sectionUrl(section),
        })
      }
    }
  }
  return out
}
