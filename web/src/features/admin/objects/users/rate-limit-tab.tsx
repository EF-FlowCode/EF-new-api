// eflow: 请求速率限制设置 — /admin/users/rate-limit
import { WithSystemOptions } from '../../components/with-system-options'
import { getRequestLimitsSectionContent } from '@/features/system-settings/request-limits/section-registry.tsx'
import type { RequestLimitsSettings } from '@/features/system-settings/types'

const defaults = {
  ModelRequestRateLimitEnabled: false,
  ModelRequestRateLimitCount: 0,
  ModelRequestRateLimitSuccessCount: 1000,
  ModelRequestRateLimitDurationMinutes: 1,
  ModelRequestRateLimitGroup: '',
  ModelRPMConfig: '{"enabled":false,"models":{}}',
  ModelRatio: '',
} as unknown as RequestLimitsSettings

export default function RateLimitTab() {
  return (
    <WithSystemOptions defaults={defaults}>
      {(settings) => getRequestLimitsSectionContent('rate-limit', settings)}
    </WithSystemOptions>
  )
}
