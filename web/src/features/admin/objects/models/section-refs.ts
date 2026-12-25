import type { AdminSectionRef } from '../../registry'

// eflow: models 对象各配置标签的分区定义（registry 与标签组件共用）。

export const MODELS_PRICING_SECTIONS: AdminSectionRef[] = [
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
]

export const MODELS_PARAMS_SECTIONS: AdminSectionRef[] = [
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
]

export const MODELS_DEPLOYMENTS_SECTIONS: AdminSectionRef[] = [
  {
    id: 'ionet',
    titleKey: 'io.net Deployments',
    legacy: { area: 'integrations', section: 'ionet' },
  },
]
