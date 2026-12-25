import type { AdminSectionRef } from '../../registry'

// eflow: channels 对象各配置标签的分区定义（registry 与标签组件共用）。

export const CHANNELS_HEALTH_SECTIONS: AdminSectionRef[] = [
  {
    id: 'monitoring',
    titleKey: 'Monitoring & Alerts',
    legacy: { area: 'integrations', section: 'monitoring' },
    keywords: ['Auto test', 'Auto disable'],
  },
]

export const CHANNELS_AFFINITY_SECTIONS: AdminSectionRef[] = [
  {
    id: 'channel-affinity',
    titleKey: 'Channel Affinity',
    legacy: { area: 'general', section: 'channel-affinity' },
  },
]

export const CHANNELS_RETRY_SECTIONS: AdminSectionRef[] = [
  {
    id: 'runtime-limits',
    titleKey: 'Runtime Limits',
    legacy: { area: 'request-limits', section: 'runtime-limits' },
    keywords: ['Retry Times', 'Timeout'],
  },
]
