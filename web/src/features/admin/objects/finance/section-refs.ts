import type { AdminSectionRef } from '../../registry'

// eflow: finance 对象各配置标签的分区定义（registry 与标签组件共用）。

export const FINANCE_PAYMENT_SECTIONS: AdminSectionRef[] = [
  {
    id: 'payment',
    titleKey: 'Payment Gateway',
    legacy: { area: 'integrations', section: 'payment' },
    keywords: ['Stripe', 'Epay', 'Creem', 'Waffo', 'Recharge amount tiers'],
  },
]

export const FINANCE_CURRENCY_SECTIONS: AdminSectionRef[] = [
  {
    id: 'pricing',
    titleKey: 'Pricing & Display',
    legacy: { area: 'general', section: 'pricing' },
    keywords: ['Exchange rate', 'Currency'],
  },
]
