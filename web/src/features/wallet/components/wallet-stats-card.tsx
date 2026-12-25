import { Activity, BarChart3, WalletCards } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { numberStat, quotaStat } from '@/lib/stat-value'
import { StatGroup } from '@/components/stat-group'
import type { UserWalletData } from '../types'

interface WalletStatsCardProps {
  user: UserWalletData | null
  loading: boolean
  error: boolean
  onRetry: () => void
}

export function WalletStatsCard(props: WalletStatsCardProps) {
  const { t, i18n } = useTranslation()
  const { user } = props
  const locale = i18n.language

  return (
    <div className='space-y-2'>
      <StatGroup
        aria-label={t('Current Balance')}
        loading={props.loading && !user}
        error={props.error && !user}
        errorMessage={t('Failed to load balance')}
        onRetry={props.onRetry}
        retrying={props.loading}
        items={[
          {
            key: 'balance',
            label: t('Current Balance'),
            icon: WalletCards,
            value: quotaStat(user?.quota, locale),
          },
          {
            key: 'usage',
            label: t('Total Usage'),
            icon: BarChart3,
            value: quotaStat(user?.used_quota, locale),
          },
          {
            key: 'requests',
            label: t('API Requests'),
            icon: Activity,
            value: numberStat(user?.request_count, locale),
          },
        ]}
      />
      {props.error && user && (
        <p role='alert' className='text-destructive text-sm'>
          {t('Failed to load balance')}{' '}
          {t('Showing the last successful update')}
        </p>
      )}
    </div>
  )
}
