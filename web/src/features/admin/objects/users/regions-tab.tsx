// eflow: Web 分组地区访问设置 — /admin/users/regions
import { WithSystemOptions } from '../../components/with-system-options'
import { getIntegrationsSectionContent } from '@/features/system-settings/integrations/section-registry.tsx'
import type { IntegrationSettings } from '@/features/system-settings/types'

const defaults = {
  'web_group_access.enabled': false,
  'web_group_access.rules': '[]',
} as unknown as IntegrationSettings

export default function RegionsTab() {
  return (
    <WithSystemOptions defaults={defaults}>
      {(settings) => getIntegrationsSectionContent('web-group-access', settings)}
    </WithSystemOptions>
  )
}
