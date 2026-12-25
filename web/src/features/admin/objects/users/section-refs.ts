import type { AdminSectionRef } from '../../registry'

// eflow: users 对象各标签的分区定义（registry 与标签组件共用）。

export const USERS_GROUPS_SECTIONS: AdminSectionRef[] = [
  {
    id: 'customer-tiers',
    titleKey: 'Group ratios & customer tiers',
    legacy: { area: 'models', section: 'customer-tiers' },
    keywords: ['Group Ratio', 'Token groups', 'Customer tiers', 'Ratio'],
  },
]

export const USERS_RATE_LIMIT_SECTIONS: AdminSectionRef[] = [
  {
    id: 'rate-limit',
    titleKey: 'Rate Limiting',
    legacy: { area: 'request-limits', section: 'rate-limit' },
    keywords: ['RPM'],
  },
]

export const USERS_REGIONS_SECTIONS: AdminSectionRef[] = [
  {
    id: 'web-group-access',
    titleKey: 'Web Group Access',
    legacy: { area: 'integrations', section: 'web-group-access' },
  },
]

export const USERS_ONBOARDING_SECTIONS: AdminSectionRef[] = [
  {
    id: 'quota',
    titleKey: 'Quota Settings',
    legacy: { area: 'general', section: 'quota' },
    keywords: ['New user quota', 'Referral', 'Invitation Codes'],
  },
]
