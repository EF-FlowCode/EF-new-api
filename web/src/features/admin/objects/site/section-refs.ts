import type { AdminSectionRef } from '../../registry'

// eflow: site 对象各配置标签的分区定义（registry 与标签组件共用）。

export const SITE_INFO_SECTIONS: AdminSectionRef[] = [
  {
    id: 'system-info',
    titleKey: 'System Information',
    legacy: { area: 'general', section: 'system-info' },
    keywords: ['Logo', 'Footer', 'Server address'],
  },
]

export const SITE_CONTENT_SECTIONS: AdminSectionRef[] = [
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
]

export const SITE_SIDEBAR_SECTIONS: AdminSectionRef[] = [
  {
    id: 'sidebar-modules',
    titleKey: 'Sidebar modules',
    legacy: { area: 'maintenance', section: 'sidebar-modules' },
    keywords: ['Task Logs', 'Usage Logs', 'Playground'],
  },
]

export const SITE_LOGIN_SECTIONS: AdminSectionRef[] = [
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
]

export const SITE_EMAIL_SECTIONS: AdminSectionRef[] = [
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
]

export const SITE_SYSTEM_SECTIONS: AdminSectionRef[] = [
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
]
