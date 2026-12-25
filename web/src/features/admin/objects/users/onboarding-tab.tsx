// eflow: 新用户与邀请码 — /admin/users/onboarding
import { InvitationCodes } from '@/features/invitation-codes'
import { WithSystemOptions } from '../../components/with-system-options'
import { getGeneralSectionContent } from '@/features/system-settings/general/section-registry.tsx'
import type { GeneralSettings } from '@/features/system-settings/types'
import { parseCurrencyDisplayType } from '@/lib/currency'

const defaults = {
  QuotaForNewUser: 0,
  PreConsumedQuota: 0,
  QuotaForInviter: 0,
  QuotaForInvitee: 0,
  TopUpLink: '',
  'general_setting.docs_link': '',
  'quota_setting.enable_free_model_pre_consume': true,
  AffiliateEnabled: true,
} as unknown as GeneralSettings

export default function OnboardingTab() {
  return (
    <div className='space-y-6'>
      <WithSystemOptions defaults={defaults}>
        {(settings) =>
          getGeneralSectionContent(
            'quota',
            settings,
            parseCurrencyDisplayType(settings['general_setting.quota_display_type'] as string)
          )
        }
      </WithSystemOptions>
      <InvitationCodes />
    </div>
  )
}
