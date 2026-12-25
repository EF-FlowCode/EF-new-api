// eflow: 渠道重试与超时设置 — /admin/channels/retry
import { WithSystemOptions } from '../../components/with-system-options'
import { getRequestLimitsSectionContent } from '@/features/system-settings/request-limits/section-registry.tsx'
import type { RequestLimitsSettings } from '@/features/system-settings/types'

const defaults = {
  RetryTimes: 0,
  RetryEnabled: false,
  'request_limit.timeout_seconds': 300,
} as unknown as RequestLimitsSettings

export default function RetryTab() {
  return (
    <WithSystemOptions defaults={defaults}>
      {(settings) => getRequestLimitsSectionContent('runtime-limits', settings)}
    </WithSystemOptions>
  )
}
