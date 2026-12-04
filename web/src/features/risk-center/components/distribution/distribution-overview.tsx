import { useTranslation } from 'react-i18next'
import { Skeleton } from '@/components/ui/skeleton'
import { OverviewCard } from '../../lib/shared'
import type { RiskOverview } from '../../types'

type DistributionOverviewProps = {
  overview: Partial<RiskOverview>
  /** 首次加载中，数字位置显示骨架 */
  loading: boolean
}

export function DistributionOverview({
  overview,
  loading,
}: DistributionOverviewProps) {
  const { t } = useTranslation()
  const cards = [
    { title: t('Rules'), value: overview.rule_count },
    { title: t('Blocked'), value: overview.blocked_subjects },
    { title: t('Observing'), value: overview.observed_subjects },
    { title: t('High-risk subjects'), value: overview.high_risk_subjects },
  ]

  return (
    <div className='grid grid-cols-2 gap-3 sm:grid-cols-4'>
      {cards.map((card) => (
        <OverviewCard
          key={card.title}
          title={card.title}
          value={
            loading ? <Skeleton className='h-8 w-16' /> : (card.value ?? '—')
          }
        />
      ))}
    </div>
  )
}
