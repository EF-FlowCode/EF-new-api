// eflow: 内容审核标签 — /admin/security/moderation（数据 + 敏感词配置）
import { ModerationTab } from '@/features/risk-center/components/moderation/moderation-tab'
import { WithSystemOptions } from '../../components/with-system-options'
import { getRequestLimitsSectionContent } from '@/features/system-settings/request-limits/section-registry.tsx'
import type { RequestLimitsSettings } from '@/features/system-settings/types'

const defaults = {
  CheckSensitiveEnabled: false,
  CheckSensitiveOnPromptEnabled: false,
  SensitiveWords: '',
} as unknown as RequestLimitsSettings

function SensitiveWordsSection() {
  return (
    <WithSystemOptions defaults={defaults}>
      {(settings) =>
        getRequestLimitsSectionContent('sensitive-words', settings)
      }
    </WithSystemOptions>
  )
}

export default function SecurityModerationTab() {
  return (
    <div className='space-y-6'>
      <ModerationTab />
      <SensitiveWordsSection />
    </div>
  )
}
