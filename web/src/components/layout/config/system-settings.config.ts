import { type TFunction } from 'i18next'
import {
  Activity,
  BadgePercent,
  Box,
  CreditCard,
  FileText,
  Gauge,
  Gift,
  Headset,
  KeyRound,
  LayoutDashboard,
  ListTodo,
  Megaphone,
  Plug,
  Radio,
  Receipt,
  RotateCcw,
  ScrollText,
  Settings,
  ShieldAlert,
  ShieldCheck,
  Sliders,
  Tags,
  Ticket,
  Users,
  Wrench,
} from 'lucide-react'
import { ROLE } from '@/lib/roles'
import { WORKSPACE_IDS } from '../lib/workspace-resolution'
import { type NavGroup } from '../types'
import {
  getDomainFirstUrl,
  getDomainSectionUrls,
  getSystemSettingsLandingUrl,
  SYSTEM_SETTINGS_LANDING_DOMAIN_ID,
} from './admin-domains'

/**
 * 管理工作区的侧栏菜单。
 *
 * eflow: 按站长的工作对象分 7 组：总览 / 网关 / 客户 / 财务 / 工单 / 日志与风控 / 系统设置。
 *   - 运营页（渠道、用户、工单…）和设置领域（/system-settings/<area>/<section>）按对象
 *     放在一起，不做“运营 vs 配置”二分；设置领域的分区归属见 admin-domains.ts。
 *   - 数据看板、日志、充值订单、分组监控是用户端与管理端共用的路由（管理员身份下是全站
 *     视图）。这里只是给管理工作区加入口，URL 不变；进入后侧栏留在管理工作区靠
 *     lib/workspace-resolution.ts 的“共用路径沿用上一次所在的工作区”。
 *
 * 可见性只由 minRole 决定（lib/nav-visibility.ts），不受侧栏模块开关影响。共用页面的
 * minRole 必须等于该页面开始显示全站数据的角色（与 workspace-resolution.ts 的
 * SHARED_PATHS 一致），否则会给只看得到自己数据的人显示管理端入口。
 */
export const WORKSPACE_SYSTEM_SETTINGS_ID = WORKSPACE_IDS.SYSTEM_SETTINGS

export function getSystemSettingsNavGroups(t: TFunction): NavGroup[] {
  return [
    {
      id: 'insights',
      title: t('Insights'),
      items: [
        {
          title: t('Data overview'),
          url: '/dashboard/overview',
          icon: Activity,
          minRole: ROLE.ADMIN,
        },
        {
          // /dashboard/users（用户分析）是数据分析页内的标签
          title: t('Data analytics'),
          url: '/dashboard/models',
          activeUrls: ['/dashboard/users'],
          icon: LayoutDashboard,
          minRole: ROLE.ADMIN,
        },
      ],
    },
    {
      id: 'gateway',
      title: t('Gateway'),
      items: [
        {
          title: t('Channels'),
          url: '/channels',
          icon: Radio,
          minRole: ROLE.ADMIN,
        },
        {
          // 部署（/models/deployments）是模型页内的标签
          title: t('Models'),
          url: '/models/metadata',
          activeUrls: ['/models/deployments'],
          icon: Box,
          minRole: ROLE.ADMIN,
        },
        {
          title: t('Model Pricing'),
          url: getDomainFirstUrl('model-pricing'),
          activeUrls: getDomainSectionUrls('model-pricing'),
          icon: Tags,
          minRole: ROLE.SUPER_ADMIN,
        },
        {
          // 管理员始终可进（能看全部分组并管理分类），不依赖“是否有公开监控分组”
          title: t('Group Monitoring'),
          url: '/group-monitoring',
          icon: Gauge,
          minRole: ROLE.ADMIN,
        },
        {
          // 领域制：渠道亲和 / 全局模型行为 / 各厂商参数，跨后端 general+models 区，
          // 入口落到第一个分区，进入后页内是「领域 tab」。
          title: t('Gateway Settings'),
          url: getDomainFirstUrl('gateway'),
          activeUrls: getDomainSectionUrls('gateway'),
          icon: Sliders,
          minRole: ROLE.SUPER_ADMIN,
        },
      ],
    },
    {
      id: 'customer',
      title: t('Customers'),
      items: [
        {
          title: t('Users'),
          url: '/users',
          icon: Users,
          minRole: ROLE.SUPPORT,
        },
        {
          title: t('Customer tiers & discounts'),
          url: getDomainFirstUrl('customer-benefits'),
          activeUrls: getDomainSectionUrls('customer-benefits'),
          icon: BadgePercent,
          minRole: ROLE.SUPER_ADMIN,
        },
        {
          title: t('Invitation Codes'),
          url: '/invitation-codes',
          icon: Gift,
          minRole: ROLE.ADMIN,
        },
        {
          title: t('Redemption Codes'),
          url: '/redemption-codes',
          icon: Ticket,
          minRole: ROLE.ADMIN,
        },
      ],
    },
    {
      id: 'finance',
      title: t('Finance'),
      items: [
        {
          // 客服起即可只读查看全部用户的充值订单（补单仍要管理员）
          title: t('Topup orders'),
          url: '/topup-history',
          icon: Receipt,
          minRole: ROLE.SUPPORT,
        },
        {
          // 独立页面（不是设置分区），路由守卫仅放行超级管理员
          title: t('Usage refunds'),
          url: '/usage-refunds',
          icon: RotateCcw,
          minRole: ROLE.SUPER_ADMIN,
        },
        {
          // 领域制：支付网关 / 配额规则 / 定价与显示 / 签到奖励，跨 integrations+general 区。
          title: t('Billing Settings'),
          url: getDomainFirstUrl('finance'),
          activeUrls: getDomainSectionUrls('finance'),
          icon: CreditCard,
          minRole: ROLE.SUPER_ADMIN,
        },
      ],
    },
    {
      id: 'tickets',
      title: t('Tickets'),
      items: [
        {
          title: t('Ticket admin'),
          url: '/admin-tickets',
          icon: Headset,
          minRole: ROLE.SUPPORT,
        },
        {
          title: t('Ticket Settings'),
          url: getDomainFirstUrl('ticket'),
          activeUrls: getDomainSectionUrls('ticket'),
          icon: Wrench,
          minRole: ROLE.SUPER_ADMIN,
        },
      ],
    },
    {
      id: 'logs-risk',
      title: t('Logs & risk control'),
      items: [
        {
          title: t('Usage Logs'),
          url: '/usage-logs/common',
          icon: FileText,
          minRole: ROLE.ADMIN,
        },
        {
          title: t('Task Logs'),
          url: '/usage-logs/task',
          activeUrls: ['/usage-logs/drawing'],
          icon: ListTodo,
          minRole: ROLE.ADMIN,
        },
        {
          // 不带 scope：管理员从这里进看全站记录（用户工作区的入口固定 scope=self）
          title: t('Audit Logs'),
          url: '/audit-logs',
          icon: ScrollText,
          minRole: ROLE.ADMIN,
        },
        {
          title: t('Risk Center'),
          url: '/risk-center',
          icon: ShieldAlert,
          minRole: ROLE.ADMIN,
        },
      ],
    },
    {
      // 全部是设置领域入口（跨后端区，进入后页内是「领域 tab」），仅超级管理员可见。
      // 第一项同时是 /system-settings 和头像菜单「系统设置」的落点。
      id: 'system',
      title: t('System Settings'),
      items: [
        {
          title: t('Site Settings'),
          url: getSystemSettingsLandingUrl(),
          activeUrls: getDomainSectionUrls(SYSTEM_SETTINGS_LANDING_DOMAIN_ID),
          icon: Megaphone,
          minRole: ROLE.SUPER_ADMIN,
        },
        {
          title: t('Login & Authentication'),
          url: getDomainFirstUrl('customer-auth'),
          activeUrls: getDomainSectionUrls('customer-auth'),
          icon: KeyRound,
          minRole: ROLE.SUPER_ADMIN,
        },
        {
          title: t('Request Security'),
          url: getDomainFirstUrl('request-security'),
          activeUrls: getDomainSectionUrls('request-security'),
          icon: ShieldCheck,
          minRole: ROLE.SUPER_ADMIN,
        },
        {
          title: t('Integration Settings'),
          url: getDomainFirstUrl('notify'),
          activeUrls: getDomainSectionUrls('notify'),
          icon: Plug,
          minRole: ROLE.SUPER_ADMIN,
        },
        {
          title: t('System & Ops'),
          url: getDomainFirstUrl('system'),
          activeUrls: getDomainSectionUrls('system'),
          icon: Settings,
          minRole: ROLE.SUPER_ADMIN,
        },
      ],
    },
  ]
}
