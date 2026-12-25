import { lazy, Suspense, useState } from 'react'
import { keepPreviousData, useQuery } from '@tanstack/react-query'
import {
  ChartNoAxesCombined,
  Coins,
  Hash,
  Layers,
  RefreshCw,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { getRequestErrorMessage, unwrapApiResult } from '@/lib/api'
import { numberStat, quotaStat } from '@/lib/stat-value'
import {
  computeTimeRange,
  getRollingDateRange,
  type TimeGranularity,
} from '@/lib/time'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import {
  Empty,
  EmptyContent,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from '@/components/ui/empty'
import { Skeleton } from '@/components/ui/skeleton'
import { CompactDateTimeRangePicker } from '@/components/compact-date-time-range-picker'
import { DebouncedSearchInput } from '@/components/data-table'
import { ErrorState } from '@/components/error-state'
import { Segmented } from '@/components/segmented'
import { StatGroup } from '@/components/stat-group'
import { getUserQuotaDates } from '@/features/dashboard/api'
import {
  TIME_GRANULARITY_OPTIONS,
  TIME_RANGE_PRESETS,
} from '@/features/dashboard/constants'
import {
  buildQueryParams,
  calculateDashboardStats,
  getSavedChartPreferences,
  safeDivide,
  saveChartPreferences,
} from '@/features/dashboard/lib'
import type {
  DashboardChartPreferences,
  QuotaDataItem,
} from '@/features/dashboard/types'

const LazyModelCharts = lazy(() =>
  import('./model-charts').then((m) => ({ default: m.ModelCharts }))
)
const LazyConsumptionDistributionChart = lazy(() =>
  import('./consumption-distribution-chart').then((m) => ({
    default: m.ConsumptionDistributionChart,
  }))
)

/** 选了预设就记天数（每次取数按当前时间往前推），自定义则记起止时间 */
type RangeState = { days: number } | { start: Date; end: Date }

const NO_DATA: QuotaDataItem[] = []

/**
 * eflow: 模型调用分析，两端共用。siteWide 由调用方决定（管理端看全站，用户端只看自己），
 * 不在这里按角色判断。
 */
export function useModelAnalytics({ siteWide }: { siteWide: boolean }) {
  const [preferences, setPreferences] = useState(getSavedChartPreferences)
  const [range, setRange] = useState<RangeState>(() => ({
    days: preferences.defaultTimeRangeDays,
  }))
  const [username, setUsername] = useState('')

  const granularity = preferences.defaultTimeGranularity
  const minutes =
    'days' in range
      ? range.days * 24 * 60
      : (range.end.getTime() - range.start.getTime()) / 60_000

  const query = useQuery({
    queryKey: ['model-analytics', siteWide, range, granularity, username],
    queryFn: async () => {
      const { start, end } =
        'days' in range ? getRollingDateRange(range.days) : range
      const result = await getUserQuotaDates(
        buildQueryParams(computeTimeRange(1, start, end), {
          time_granularity: granularity,
          username: siteWide ? username : undefined,
        }),
        siteWide
      )
      return unwrapApiResult(result, 'Failed to load') ?? NO_DATA
    },
    placeholderData: keepPreviousData,
    retry: false,
    meta: { handlesServerError: true },
  })

  // 上次选的范围、粒度和图表直接记住，不需要单独的「偏好设置」
  const updatePreferences = (patch: Partial<DashboardChartPreferences>) => {
    const next = { ...preferences, ...patch }
    setPreferences(next)
    saveChartPreferences(next)
  }

  return {
    siteWide,
    query,
    range,
    minutes,
    granularity,
    preferences,
    username,
    setUsername,
    updatePreferences,
    selectDays: (days: number) => {
      setRange({ days })
      updatePreferences({ defaultTimeRangeDays: days })
    },
    // 结束时间不超过现在：「本月」会选到月底，31 天的月份会超出接口 30 天的上限
    selectCustom: (start: Date, end: Date) => {
      const now = new Date()
      setRange({ start, end: end > now && start < now ? now : end })
    },
  }
}

type ModelAnalyticsState = ReturnType<typeof useModelAnalytics>

export function ModelAnalyticsControls({
  state,
}: {
  state: ModelAnalyticsState
}) {
  const { t } = useTranslation()
  const { range, query } = state
  const custom = 'days' in range ? null : range

  return (
    <div className='flex max-w-full flex-wrap items-center gap-2'>
      {state.siteWide && (
        <DebouncedSearchInput
          value={state.username}
          onCommit={state.setUsername}
          placeholder={t('Filter by username')}
          className='h-9 w-full sm:h-8 sm:w-44'
        />
      )}
      <Segmented
        aria-label={t('Time range')}
        value={'days' in range ? String(range.days) : null}
        options={TIME_RANGE_PRESETS.map((preset) => ({
          value: String(preset.days),
          label: t(preset.label),
        }))}
        onChange={(value) => state.selectDays(Number(value))}
      />
      <CompactDateTimeRangePicker
        start={custom?.start}
        end={custom?.end}
        onChange={({ start, end }) => {
          if (start && end && start < end) state.selectCustom(start, end)
        }}
        className='h-9 w-auto max-w-full sm:h-8'
      />
      <Segmented
        aria-label={t('Time Granularity')}
        value={state.granularity}
        options={TIME_GRANULARITY_OPTIONS.map((option) => ({
          value: option.value as TimeGranularity,
          label: t(option.label),
        }))}
        onChange={(value) =>
          state.updatePreferences({ defaultTimeGranularity: value })
        }
      />
      <Button
        variant='outline'
        size='icon'
        className='size-9 sm:size-8'
        aria-label={t('Refresh')}
        title={t('Refresh')}
        disabled={query.isFetching}
        onClick={() => void query.refetch()}
      >
        <RefreshCw
          className={cn('size-3.5', query.isFetching && 'animate-spin')}
        />
      </Button>
    </div>
  )
}

export function ModelAnalyticsContent({
  state,
}: {
  state: ModelAnalyticsState
}) {
  const { t, i18n } = useTranslation()
  const { query, minutes, range } = state

  if (query.isError) {
    return (
      <div className='rounded-lg border'>
        <ErrorState
          title={t('Failed to load')}
          description={getRequestErrorMessage(query.error, '') || undefined}
          onRetry={() => void query.refetch()}
        />
      </div>
    )
  }

  const loading = query.isPending
  const data = query.data ?? NO_DATA

  if (!loading && data.length === 0) {
    const canWiden = !('days' in range) || range.days < 7
    return (
      <Empty className='min-h-80 border'>
        <EmptyHeader>
          <EmptyMedia variant='icon'>
            <ChartNoAxesCombined />
          </EmptyMedia>
          <EmptyTitle>{t('No model usage data')}</EmptyTitle>
          <EmptyDescription>
            {t('There were no calls in the selected time range.')}
          </EmptyDescription>
        </EmptyHeader>
        {canWiden && (
          <EmptyContent>
            <Button
              variant='outline'
              size='sm'
              onClick={() => state.selectDays(7)}
            >
              {t('View the last 7 days')}
            </Button>
          </EmptyContent>
        )}
      </Empty>
    )
  }

  const stats = calculateDashboardStats(data)
  const locale = i18n.language

  return (
    <div
      className={cn(
        'space-y-4 transition-opacity',
        query.isPlaceholderData && 'opacity-60'
      )}
    >
      <StatGroup
        aria-label={t('Usage')}
        loading={loading}
        items={[
          {
            key: 'quota',
            label: t('Total Quota'),
            icon: Coins,
            value: quotaStat(stats.totalQuota, locale),
          },
          {
            key: 'requests',
            label: t('Requests'),
            icon: Hash,
            value: numberStat(stats.totalCount, locale),
          },
          {
            key: 'tokens',
            label: t('Total Tokens'),
            icon: Layers,
            value: numberStat(stats.totalTokens, locale),
          },
        ]}
        secondary={[
          {
            key: 'cache-read',
            label: t('Cache Read'),
            value: numberStat(stats.totalCacheReadTokens, locale),
          },
          {
            key: 'cache-write',
            label: t('Cache Write'),
            value: numberStat(stats.totalCacheCreationTokens, locale),
          },
          {
            key: 'rpm',
            label: t('Average RPM'),
            value: numberStat(safeDivide(stats.totalCount, minutes), locale),
          },
          {
            key: 'tpm',
            label: t('Average TPM'),
            value: numberStat(safeDivide(stats.totalTokens, minutes), locale),
          },
        ]}
      />
      <Suspense fallback={<ChartFallback />}>
        <LazyConsumptionDistributionChart
          data={data}
          loading={loading}
          defaultChartType={state.preferences.consumptionDistributionChart}
          onChartTypeChange={(value) =>
            state.updatePreferences({ consumptionDistributionChart: value })
          }
          timeGranularity={state.granularity}
        />
      </Suspense>
      <Suspense fallback={<ChartFallback />}>
        <LazyModelCharts
          data={data}
          loading={loading}
          defaultChartTab={state.preferences.modelAnalyticsChart}
          onChartTabChange={(value) =>
            state.updatePreferences({ modelAnalyticsChart: value })
          }
          timeGranularity={state.granularity}
        />
      </Suspense>
    </div>
  )
}

function ChartFallback() {
  return (
    <div className='rounded-lg border p-4'>
      <Skeleton className='h-8 w-full max-w-md' />
      <Skeleton className='mt-4 h-72 w-full' />
    </div>
  )
}
