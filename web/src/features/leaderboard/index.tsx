import { useMemo, useState, type ReactNode } from 'react'
import axios from 'axios'
import { useQuery } from '@tanstack/react-query'
import { RefreshCw } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { useAuthStore } from '@/stores/auth-store'
import { getRequestErrorMessage } from '@/lib/api'
import { getLobeIcon } from '@/lib/lobe-icon'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { ListEmpty } from '@/components/data-table'
import { ErrorState } from '@/components/error-state'
import { InlineError } from '@/components/inline-error'
import { SectionPageLayout } from '@/components/layout'
import { Segmented } from '@/components/segmented'
import {
  levelTextColor,
  performanceTextColor,
} from '@/features/group-monitoring/lib/model-performance'
import { getPerfMetricsSummary } from '@/features/performance-metrics/api'
import {
  formatLatency,
  formatThroughput,
} from '@/features/performance-metrics/lib/format'
import type { PerfModelSummary } from '@/features/performance-metrics/types'
import { getPricing } from '@/features/pricing/api'
import { getModelRanking } from './api'
import { formatPeriod, formatTrend, rankHistory } from './lib'
import { MiniSparkline } from './mini-sparkline'
import type {
  LeaderboardRange,
  ModelRankingEntry,
  ModelRankingPayload,
} from './types'

// eflow: 标签如实化——后端是滚动窗口(now-7d/30d/365d)，并非自然周/月/年，
// 故改用「近 N 天 / 近 1 年」措辞，消除「本周=本自然周」的误解。
const RANGES: { value: LeaderboardRange; labelKey: string }[] = [
  { value: 'today', labelKey: 'Today' },
  { value: 'week', labelKey: 'Last 7 Days' },
  { value: 'month', labelKey: 'Last 30 Days' },
  { value: 'year', labelKey: 'Last 1 Year' },
  { value: 'all', labelKey: 'All Time' },
]

type VendorInfo = { icon?: string; name?: string }
type PerfByModel = Map<string, PerfModelSummary>

// 厂商图标是装饰信息，取不到就显示首字母。模型广场可能要求登录，访客会拿到 401，
// 所以这里自己吞掉错误，不能走全局的「登录过期」处理。
async function loadVendors(): Promise<Map<string, VendorInfo>> {
  try {
    const res = await getPricing({
      skipErrorHandler: true,
      skipBusinessError: true,
    })
    const byId = new Map((res?.vendors ?? []).map((v) => [v.id, v]))
    return new Map(
      (res?.data ?? []).map((model) => {
        const vendor = model.vendor_id ? byId.get(model.vendor_id) : undefined
        return [
          model.model_name,
          {
            icon: vendor?.icon ?? model.vendor_icon,
            name: vendor?.name ?? model.vendor_name,
          },
        ]
      })
    )
  } catch {
    return new Map()
  }
}

/** 近 24 小时实测性能；访客没有权限时返回 null，页面不显示这部分 */
async function loadPerformance(): Promise<PerfByModel | null> {
  try {
    const res = await getPerfMetricsSummary(24, { inlineError: true })
    if (!res.success) throw new Error(res.message)
    return new Map(res.data.models.map((model) => [model.model_name, model]))
  } catch (error) {
    if (axios.isAxiosError(error) && error.response?.status === 401) return null
    throw error
  }
}

const queryDefaults = {
  staleTime: 60_000,
  retry: 1,
  meta: { handlesServerError: true },
} as const

export function Leaderboard() {
  const { t } = useTranslation()
  const [range, setRange] = useState<LeaderboardRange>('week')
  const viewerId = useAuthStore((state) => state.auth.user?.id) ?? null

  const ranking = useQuery({
    ...queryDefaults,
    queryKey: ['leaderboard', 'ranking', range],
    queryFn: () => getModelRanking(range),
  })
  const performance = useQuery({
    ...queryDefaults,
    queryKey: ['leaderboard', 'performance', viewerId],
    queryFn: loadPerformance,
  })
  const vendors = useQuery({
    ...queryDefaults,
    queryKey: ['leaderboard', 'vendors', viewerId],
    queryFn: loadVendors,
  })

  const refreshing = ranking.isFetching || performance.isFetching
  const refresh = () => {
    void ranking.refetch()
    void performance.refetch()
    void vendors.refetch()
  }

  const renderContent = () => {
    if (ranking.isPending) {
      return (
        <div className='space-y-3' aria-busy='true'>
          <Skeleton className='h-10 w-full' />
          {[0, 1, 2, 3, 4, 5].map((i) => (
            <Skeleton key={i} className='h-14 w-full' />
          ))}
        </div>
      )
    }
    if (!ranking.data) {
      return (
        <ErrorState
          title={t('Failed to load leaderboard')}
          description={getRequestErrorMessage(ranking.error, '')}
          onRetry={() => void ranking.refetch()}
        />
      )
    }
    if (ranking.data.ranking.length === 0) {
      return (
        <ListEmpty title={t('No model usage in this period')}>
          {range !== 'all' && (
            <Button
              type='button'
              variant='outline'
              size='sm'
              onClick={() => setRange('all')}
            >
              {t('View all time')}
            </Button>
          )}
        </ListEmpty>
      )
    }
    return (
      <>
        {ranking.isError && (
          <InlineError
            message={t('Refresh failed; showing the last loaded data')}
          />
        )}
        {performance.isError && (
          <InlineError
            message={t('Failed to load performance data')}
            onRetry={() => void performance.refetch()}
            retrying={performance.isFetching}
          />
        )}
        <RankingBasis
          range={range}
          data={ranking.data}
          showPerformance={performance.data != null}
        />
        <RankingList
          data={ranking.data}
          showTrend={range !== 'all'}
          vendors={vendors.data}
          performance={performance.data ?? undefined}
        />
      </>
    )
  }

  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>{t('Leaderboard')}</SectionPageLayout.Title>
      <SectionPageLayout.Description>
        {t('Most-used models on this platform')}
      </SectionPageLayout.Description>
      <SectionPageLayout.Actions>
        <Segmented
          aria-label={t('Time range')}
          value={range}
          onChange={setRange}
          options={RANGES.map((option) => ({
            value: option.value,
            label: t(option.labelKey),
          }))}
        />
        <Button
          type='button'
          variant='outline'
          size='sm'
          onClick={refresh}
          disabled={refreshing}
        >
          <RefreshCw className={cn('size-3.5', refreshing && 'animate-spin')} />
          {t('Refresh')}
        </Button>
      </SectionPageLayout.Actions>
      <SectionPageLayout.Content>
        {/* monitoring-dashboard 提供成功率的状态颜色变量 */}
        <div className='monitoring-dashboard space-y-4'>{renderContent()}</div>
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}

/**
 * eflow: 口径只在这里讲一次。日期全部来自本次返回的数据（window_start / prev_start /
 * generated_at），不会和后端窗口漂移；没有显示的指标不解释。
 */
function RankingBasis({
  range,
  data,
  showPerformance,
}: {
  range: LeaderboardRange
  data: ModelRankingPayload
  showPerformance: boolean
}) {
  const { t } = useTranslation()
  const items: { label: string; text: string }[] = []

  if (range === 'all') {
    items.push({ label: t('Window'), text: t('All history') })
  } else {
    const today = range === 'today'
    items.push(
      {
        label: t('Window'),
        text: `${
          today
            ? `${t('Today')} 00:00 – ${t('now')}`
            : formatPeriod(data.window_start, data.generated_at)
        } (UTC+8)`,
      },
      {
        label: t('Usage change'),
        text: t('vs {{period}}; small baselines can swing sharply', {
          period: today
            ? t('Yesterday, same elapsed window')
            : formatPeriod(data.prev_start, data.window_start),
        }),
      }
    )
  }
  if (showPerformance) {
    items.push({ label: t('Measured perf'), text: t('always last 24h') })
  }

  return (
    <dl className='bg-muted/30 flex flex-wrap gap-x-6 gap-y-1.5 rounded-lg border px-3 py-2.5 text-xs sm:px-4'>
      {items.map((item) => (
        <div key={item.label} className='flex min-w-0 gap-2'>
          <dt className='text-muted-foreground shrink-0'>{item.label}</dt>
          <dd className='min-w-0 break-words tabular-nums'>{item.text}</dd>
        </div>
      ))}
    </dl>
  )
}

function RankingList({
  data,
  showTrend,
  vendors,
  performance,
}: {
  data: ModelRankingPayload
  showTrend: boolean
  vendors?: Map<string, VendorInfo>
  performance?: PerfByModel
}) {
  const ranks = useMemo(
    () => rankHistory(data.rank_series ?? []),
    [data.rank_series]
  )
  const middle = Math.ceil(data.ranking.length / 2)
  const columns = [data.ranking.slice(0, middle), data.ranking.slice(middle)]

  return (
    <div className='grid grid-cols-1 rounded-lg border @5xl/content:grid-cols-2'>
      {columns.map(
        (entries, index) =>
          entries.length > 0 && (
            <ol
              key={index}
              start={entries[0].rank}
              className={cn(
                '@container/rank mx-4 min-w-0 divide-y',
                index === 1 &&
                  'border-t @5xl/content:ms-0 @5xl/content:border-s @5xl/content:border-t-0 @5xl/content:ps-4'
              )}
            >
              {entries.map((entry) => (
                <RankingRow
                  key={entry.model_name}
                  entry={entry}
                  vendor={vendors?.get(entry.model_name)}
                  performance={performance}
                  ranks={ranks.get(entry.model_name)}
                  showTrend={showTrend}
                />
              ))}
            </ol>
          )
      )}
    </div>
  )
}

function RankingRow({
  entry,
  vendor,
  performance,
  ranks,
  showTrend,
}: {
  entry: ModelRankingEntry
  vendor?: VendorInfo
  performance?: PerfByModel
  ranks?: number[]
  showTrend: boolean
}) {
  const { t } = useTranslation()
  const perf = performance?.get(entry.model_name)
  const latencySeries = perf?.latency_series ?? []

  return (
    <li className='flex items-start gap-3 py-3'>
      <div className='text-muted-foreground w-6 shrink-0 pt-1 text-end text-sm tabular-nums'>
        {entry.rank}
      </div>
      <div className='bg-muted/40 flex size-7 shrink-0 items-center justify-center overflow-hidden rounded-md'>
        {vendor?.icon ? (
          getLobeIcon(vendor.icon, 24)
        ) : (
          <span className='text-muted-foreground text-xs font-bold'>
            {entry.model_name.charAt(0).toUpperCase() || '?'}
          </span>
        )}
      </div>
      <div className='min-w-0 flex-1'>
        <div className='flex items-start justify-between gap-3'>
          <div className='min-w-0'>
            <div className='text-sm font-medium [overflow-wrap:anywhere]'>
              {entry.model_name}
            </div>
            {vendor?.name && (
              <div className='text-muted-foreground text-xs break-words'>
                {vendor.name}
              </div>
            )}
          </div>
          {showTrend && <UsageChange entry={entry} />}
        </div>
        {/* 各行的列宽相同：窄时自然换行，中等宽度两列，够宽时四列 */}
        <dl className='mt-1.5 flex flex-wrap gap-x-4 gap-y-1 text-xs @md/rank:grid @md/rank:grid-cols-2 @xl/rank:grid-cols-4'>
          {perf && (
            <>
              <Metric label={t('Latency')}>
                {formatLatency(perf.avg_latency_ms)}
                {latencySeries.length > 1 && (
                  <MiniSparkline
                    values={latencySeries}
                    tone='perf'
                    className='hidden @md/rank:block'
                    ariaLabel={t('Latency trend (last 24h)')}
                  />
                )}
              </Metric>
              <Metric label={t('Throughput')}>
                {formatThroughput(perf.avg_tps)}
              </Metric>
              <Metric label={t('Success rate')}>
                <span
                  style={{ color: performanceTextColor(perf.success_rate) }}
                >
                  {perf.success_rate.toFixed(1)}%
                </span>
              </Metric>
            </>
          )}
          {performance && !perf && (
            <div className='text-muted-foreground @xl/rank:col-span-3'>
              {t('No model samples in the last 24 hours')}
            </div>
          )}
          {ranks && ranks.length > 1 && (
            <Metric label={t('Rank trend')} className='hidden @md/rank:flex'>
              <MiniSparkline
                values={ranks}
                tone='rank'
                invert
                ariaLabel={t('Ranking position over time')}
              />
            </Metric>
          )}
        </dl>
      </div>
    </li>
  )
}

function Metric({
  label,
  className,
  children,
}: {
  label: string
  className?: string
  children: ReactNode
}) {
  return (
    <div
      className={cn(
        'flex min-w-0 flex-wrap content-start items-center gap-x-1.5',
        className
      )}
    >
      <dt className='text-muted-foreground'>{label}</dt>
      <dd className='flex items-center gap-1.5 font-medium whitespace-nowrap tabular-nums'>
        {children}
      </dd>
    </div>
  )
}

// eflow: 脱敏排行榜——不展示绝对 token 用量(防反推流水)，只留相对涨跌%。
// 真实用量在 admin-api 后台看。
function UsageChange({ entry }: { entry: ModelRankingEntry }) {
  const { t } = useTranslation()
  if (!entry.trend_known) {
    return (
      <span className='text-muted-foreground shrink-0 pt-0.5 text-xs'>
        {t('Newly listed')}
      </span>
    )
  }
  const trend = formatTrend(entry.trend_pct)
  return (
    <span
      className='shrink-0 pt-0.5 text-xs font-medium tabular-nums'
      style={{ color: levelTextColor(trend.up ? 'healthy' : 'outage') }}
    >
      <span className='sr-only'>{t('Usage change')} </span>
      {trend.label}
    </span>
  )
}
