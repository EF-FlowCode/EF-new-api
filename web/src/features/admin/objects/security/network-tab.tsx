// eflow: SSRF 防护设置 — /admin/security/network
import { WithSystemOptions } from '../../components/with-system-options'
import { getRequestLimitsSectionContent } from '@/features/system-settings/request-limits/section-registry.tsx'
import type { RequestLimitsSettings } from '@/features/system-settings/types'

const defaults = {
  CheckSSRFEnabled: false,
  'ssrf.allowed_domains': '',
  'ssrf.allowed_ips': '',
} as unknown as RequestLimitsSettings

export default function NetworkTab() {
  return (
    <WithSystemOptions defaults={defaults}>
      {(settings) => getRequestLimitsSectionContent('ssrf', settings)}
    </WithSystemOptions>
  )
}
