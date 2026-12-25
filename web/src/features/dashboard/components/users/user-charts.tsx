import { useMemo, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { VChart } from '@visactor/react-vchart'
import { Users } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { getRequestErrorMessage, unwrapApiResult } from '@/lib/api'
import {
  computeTimeRange,
  getRollingDateRange,
  type TimeGranularity,
} from '@/lib/time'
import { VCHART_OPTION } from '@/lib/vchart'
import { Skeleton } from '@/components/ui/skeleton'
import { ErrorState } from '@/components/error-state'
import { Segmented } from '@/components/segmented'
import { getUserQuotaDataByUsers } from '@/features/dashboard/api'
import {
  TIME_GRANULARITY_OPTIONS,
  TIME_RANGE_PRESETS,
} from '@/features/dashboard/constants'
import {
  getDefaultDays,
  getSavedGranularity,
  processUserChartData,
  saveGranularity,
} from '@/features/dashboard/lib'
import type { QuotaDataItem } from '@/features/dashboard/types'
import { useVChartTheme } from '../models/use-vchart-theme'

const USER_CHARTS = [
  { labelKey: 'User Consumption Ranking', specKey: 'spec_user_rank' },
  { labelKey: 'User Consumption Trend', specKey: 'spec_user_trend' },
] as const

const TOP_USER_LIMITS = ['5', '10', '20', '50'] as const
type TopUserLimit = (typeof TOP_USER_LIMITS)[number]

const NO_DATA: QuotaDataItem[] = []

/** 全站用户消费统计，只在管理端 /admin/overview/analytics?view=users */
export function UserCharts() {
  const { t } = useTranslation()
  const { ready, theme } = useVChartTheme()
  const [granularity, setGranularity] = useState<TimeGranularity>(() =>
    getSavedGranularity()
  )
  const [days, setDays] = useState(() => getDefaultDays(granularity))
  const [limit, setLimit] = useState<TopUserLimit>('10')

  const query = useQuery({
    queryKey: ['dashboard', 'user-quota', days],
    queryFn: async () => {
      const { start, end } = getRollingDateRange(days)
      const result = await getUserQuotaDataByUsers(
        computeTimeRange(days, start, end)
      )
      return unwrapApiResult(result, 'Failed to load') ?? NO_DATA
    },
    staleTime: 60_000,
    retry: false,
    meta: { handlesServerError: true },
  })
  const data = query.data ?? NO_DATA

  const chartData = useMemo(
    () => processUserChartData(data, granularity, t, Number(limit)),
    [data, granularity, t, limit]
  )

  return (
    <div className='space-y-4'>
      <div className='flex flex-wrap items-center gap-2'>
        <Segmented
          aria-label={t('Time range')}
          value={String(days)}
          options={TIME_RANGE_PRESETS.map((preset) => ({
            value: String(preset.days),
            label: t(preset.label),
          }))}
          onChange={(value) => setDays(Number(value))}
        />
        <Segmented<TimeGranularity>
          aria-label={t('Time Granularity')}
          value={granularity}
          options={TIME_GRANULARITY_OPTIONS.map((option) => ({
            value: option.value,
            label: t(option.label),
          }))}
          onChange={(value) => {
            setGranularity(value)
            saveGranularity(value)
            setDays(getDefaultDays(value))
          }}
        />
        <Segmented
          aria-label={t('Top Users')}
          value={limit}
          options={TOP_USER_LIMITS.map((value) => ({
            value,
            label: t('Top {{count}}', { count: Number(value) }),
          }))}
          onChange={setLimit}
        />
      </div>

      {query.isError ? (
        <div className='rounded-lg border'>
          <ErrorState
            title={t('Failed to load')}
            description={getRequestErrorMessage(query.error, '') || undefined}
            onRetry={() => void query.refetch()}
          />
        </div>
      ) : (
        USER_CHARTS.map((chart) => (
          <section
            key={chart.specKey}
            className='overflow-hidden rounded-lg border'
          >
            <div className='flex items-center gap-2 border-b px-4 py-3 sm:px-5'>
              <Users
                className='text-muted-foreground/60 size-4'
                aria-hidden='true'
              />
              <h2 className='text-sm font-semibold'>{t(chart.labelKey)}</h2>
            </div>
            <div className='h-[300px] p-2 sm:h-96'>
              {query.isPending || !ready ? (
                <Skeleton className='h-full w-full' />
              ) : (
                <VChart
                  key={`${chart.specKey}-${limit}-${theme}`}
                  spec={{
                    ...chartData[chart.specKey],
                    theme,
                    background: 'transparent',
                  }}
                  option={VCHART_OPTION}
                />
              )}
            </div>
          </section>
        ))
      )}
    </div>
  )
}
