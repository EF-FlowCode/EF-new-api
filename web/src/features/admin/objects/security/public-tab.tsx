// eflow: 敏感词设置（内容安全） — /admin/security/moderation（config aspect）
// Note: moderation-tab.tsx 是数据标签（risk center），此 public-tab 是配置标签
import { WithSystemOptions } from '../../components/with-system-options'
import { getMaintenanceSectionContent } from '@/features/system-settings/maintenance/section-registry.tsx'
import { DEFAULT_MAINTENANCE_SETTINGS } from '@/features/system-settings/maintenance/config'

export default function SecurityPublicTab() {
  return (
    <WithSystemOptions defaults={DEFAULT_MAINTENANCE_SETTINGS}>
      {(settings) => getMaintenanceSectionContent('header-navigation', settings, undefined, undefined)}
    </WithSystemOptions>
  )
}
