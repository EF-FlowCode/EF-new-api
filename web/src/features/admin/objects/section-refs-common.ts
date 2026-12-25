import type { AdminSectionRef } from '../registry'

// eflow: tickets / logs / monitoring / security 对象配置标签的分区定义。

export const TICKETS_SETTINGS_SECTIONS: AdminSectionRef[] = [
  {
    id: 'ticket',
    titleKey: 'Ticket System',
    legacy: { area: 'integrations', section: 'ticket' },
  },
]

export const LOGS_SETTINGS_SECTIONS: AdminSectionRef[] = [
  {
    id: 'logs',
    titleKey: 'Log Maintenance',
    legacy: { area: 'maintenance', section: 'logs' },
  },
]

export const SECURITY_MODERATION_SECTIONS: AdminSectionRef[] = [
  {
    id: 'sensitive-words',
    titleKey: 'Sensitive Words',
    legacy: { area: 'request-limits', section: 'sensitive-words' },
  },
]

export const SECURITY_NETWORK_SECTIONS: AdminSectionRef[] = [
  {
    id: 'ssrf',
    titleKey: 'SSRF Protection',
    legacy: { area: 'request-limits', section: 'ssrf' },
  },
]

export const SECURITY_PUBLIC_SECTIONS: AdminSectionRef[] = [
  {
    id: 'header-navigation',
    titleKey: 'Public page access',
    legacy: { area: 'maintenance', section: 'header-navigation' },
  },
]

export const MONITORING_RULES_SECTIONS: AdminSectionRef[] = [
  {
    id: 'group-monitoring',
    titleKey: 'Group Monitoring',
    legacy: { area: 'integrations', section: 'group-monitoring' },
  },
]

export const MONITORING_PERFORMANCE_SECTIONS: AdminSectionRef[] = [
  {
    id: 'performance',
    titleKey: 'Performance',
    legacy: { area: 'maintenance', section: 'performance' },
    keywords: ['Disk cache'],
  },
]

export const OVERVIEW_DASHBOARD_SETTINGS_SECTIONS: AdminSectionRef[] = [
  {
    id: 'dashboard',
    titleKey: 'Data Dashboard',
    legacy: { area: 'content', section: 'dashboard' },
  },
]
