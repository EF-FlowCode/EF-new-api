import { useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { Skeleton } from '@/components/ui/skeleton'
import { groupHistoryOptions } from '../hooks/use-monitoring-data'
import {
  formatCacheHitRate,
  RATE_LEVEL_LABEL_KEY,
  rateLevel,
} from '../lib/model-performance'
import type { HistoryPoint } from '../types'
import { TimelineBar } from './timeline-bar'

function formatTime(seconds: number): string {
  return new Date(seconds * 1000).toLocaleString([], {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    hour12: false,
  })
}

/** 固定段数、最新的在最右；历史不够长时左边补空段，宽度保持稳定。 */
export function StatusTimeline({
  history,
  segmentCount,
}: {
  history: HistoryPoint[]
  segmentCount: number
}) {
  const { t } = useTranslation()
  const points = history.slice(-segmentCount)
  const padding = segmentCount - points.length
  const segments = Array.from(
    { length: segmentCount },
    (_, index) => points[index - padding] as HistoryPoint | undefined
  )

  return (
    <TimelineBar
      aria-label={t('Status timeline')}
      rates={segments.map((point) => point?.availability_rate)}
      describe={(index) => {
        const point = segments[index]
        if (!point) return { title: t('No data'), lines: [] }
        const level = rateLevel(point.availability_rate)
        const lines = [`${t('Status')}: ${t(RATE_LEVEL_LABEL_KEY[level])}`]
        if (level !== 'none') {
          lines.push(
            `${t('Availability')}: ${point.availability_rate?.toFixed(1)}%`
          )
        }
        if (point.cache_hit_rate != null && point.cache_hit_rate >= 0) {
          lines.push(
            `${t('Cache hit')}: ${formatCacheHitRate(point.cache_hit_rate)}`
          )
        }
        return { title: formatTime(point.recorded_at), lines }
      }}
    />
  )
}

/** 列表行里的分组时间线，自己取历史 */
export function GroupTimeline({
  admin,
  groupName,
}: {
  admin: boolean
  groupName: string
}) {
  const { t } = useTranslation()
  const { data, isPending } = useQuery(groupHistoryOptions(admin, groupName))
  if (isPending) return <Skeleton className='h-5 w-full' />
  if (!data) {
    return (
      <span className='text-destructive text-xs'>
        {t('Failed to load timeline')}
      </span>
    )
  }
  return <StatusTimeline history={data.history} segmentCount={32} />
}
