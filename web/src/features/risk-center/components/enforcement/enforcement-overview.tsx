import { useTranslation } from 'react-i18next'
import { OverviewCard } from '../../lib/shared'
import type { EnforcementOverview } from '../../types'

type EnforcementOverviewCardsProps = {
  overview: Partial<EnforcementOverview>
}

export function EnforcementOverviewCards({
  overview,
}: EnforcementOverviewCardsProps) {
  const { t } = useTranslation()

  return (
    <div className='grid grid-cols-2 gap-3 sm:grid-cols-4'>
      <OverviewCard title={t('Hits (24h)')} value={overview.hits_24h ?? '—'} />
      <OverviewCard
        title={t('Disables (24h)')}
        value={overview.auto_bans_24h ?? '—'}
      />
      <OverviewCard
        title={t('Auto-disable threshold')}
        value={overview.ban_threshold ?? '—'}
      />
      <OverviewCard
        title={t('Count window (hours)')}
        value={overview.window_hours ?? '—'}
      />
    </div>
  )
}
