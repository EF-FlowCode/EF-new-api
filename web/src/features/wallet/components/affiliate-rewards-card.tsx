import { useTranslation } from 'react-i18next'
import {
  DEFAULT_CURRENCY_CONFIG,
  useSystemConfigStore,
} from '@/stores/system-config-store'
import { formatQuota } from '@/lib/format'
import { numberStat, quotaStat } from '@/lib/stat-value'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { CopyButton } from '@/components/copy-button'
import { InlineError } from '@/components/inline-error'
import { StatGroup } from '@/components/stat-group'
import { SettingsSection } from '@/features/profile/components/settings-section'
import type { UserWalletData } from '../types'

interface AffiliateRewardsCardProps {
  user: UserWalletData | null
  userLoading: boolean
  userError: boolean
  onRetryUser: () => void
  affiliateLink: string
  linkLoading: boolean
  linkError: boolean
  onRetryLink: () => void
  onTransfer: () => void
}

export function AffiliateRewardsCard(props: AffiliateRewardsCardProps) {
  const { t, i18n } = useTranslation()
  const { user, affiliateLink } = props
  const locale = i18n.language
  // 与 transfer-dialog 的最低转出额一致
  const quotaPerUnit = useSystemConfigStore(
    (state) => state.config.currency.quotaPerUnit
  )
  const minimumQuota = Math.ceil(
    quotaPerUnit > 0 ? quotaPerUnit : DEFAULT_CURRENCY_CONFIG.quotaPerUnit
  )
  const canTransfer = (user?.aff_quota ?? 0) >= minimumQuota

  return (
    <SettingsSection
      title={t('Referral Program')}
      description={t(
        'Earn rewards when your referrals add funds. Transfer accumulated rewards to your balance anytime.'
      )}
      contentClassName='space-y-4'
    >
      <StatGroup
        aria-label={t('Referral Program')}
        loading={props.userLoading && !user}
        error={props.userError && !user}
        onRetry={props.onRetryUser}
        retrying={props.userLoading}
        items={[
          {
            key: 'available',
            label: t('Available Rewards'),
            value: quotaStat(user?.aff_quota, locale),
          },
        ]}
        secondary={[
          {
            key: 'earned',
            label: t('Total Earned'),
            value: quotaStat(user?.aff_history_quota, locale),
          },
          {
            key: 'invites',
            label: t('Invites'),
            value: numberStat(user?.aff_count, locale),
          },
        ]}
      />

      {user && (
        <div className='space-y-1.5'>
          <Button
            variant='outline'
            className='w-full'
            disabled={!canTransfer}
            onClick={props.onTransfer}
          >
            {t('Transfer to Balance')}
          </Button>
          {!canTransfer && (
            <p className='text-muted-foreground text-xs'>
              {t('Rewards can be transferred once they reach {{amount}}.', {
                amount: formatQuota(minimumQuota),
              })}
            </p>
          )}
        </div>
      )}

      <div className='space-y-1.5'>
        <p className='text-sm font-medium'>{t('Referral link')}</p>
        {props.linkLoading ? (
          <Skeleton className='h-9 w-full' />
        ) : props.linkError ? (
          <InlineError
            message={t('Failed to load referral link')}
            onRetry={props.onRetryLink}
          />
        ) : (
          <div className='bg-muted/40 flex items-center gap-2 rounded-md border py-1.5 ps-3 pe-1.5'>
            <span className='min-w-0 flex-1 font-mono text-xs break-all'>
              {affiliateLink}
            </span>
            <CopyButton
              value={affiliateLink}
              tooltip={t('Copy referral link')}
              aria-label={t('Copy referral link')}
            />
          </div>
        )}
      </div>
    </SettingsSection>
  )
}
