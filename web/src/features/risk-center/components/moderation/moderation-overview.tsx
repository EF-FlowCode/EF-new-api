import { useTranslation } from 'react-i18next'
import { OverviewCard } from '../../lib/shared'
import type { ModerationOverview, ModerationQueueStats } from '../../types'

type ModerationOverviewCardsProps = {
  overview: Partial<ModerationOverview>
  queueStats: ModerationQueueStats
}

export function ModerationOverviewCards({
  overview,
  queueStats,
}: ModerationOverviewCardsProps) {
  const { t } = useTranslation()

  return (
    <div className='grid grid-cols-2 gap-3 sm:grid-cols-3'>
      <OverviewCard title={t('Rules')} value={overview.rule_count ?? '—'} />
      <OverviewCard
        title={t('Unconfigured rules')}
        value={overview.unconfigured_rule_count ?? '—'}
      />
      <OverviewCard
        title={t('Flagged (24h)')}
        value={overview.flagged_24h ?? '—'}
      />
      <OverviewCard
        title={t('In flight')}
        value={
          queueStats.worker_state?.filter(
            (worker) => worker.state === 'processing'
          ).length ?? '—'
        }
      />
      <OverviewCard
        title={t('Memory queue')}
        value={queueStats.queue_depth_memory ?? '—'}
      />
      <OverviewCard
        title={t('Redis WAL queue')}
        value={queueStats.queue_depth_redis ?? '—'}
      />
    </div>
  )
}
