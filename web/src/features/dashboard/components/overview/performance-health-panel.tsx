/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { useMemo } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Gauge, HeartPulse, Timer } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { cn } from '@/lib/utils'
import { StatGroup } from '@/components/stat-group'
import {
  getDashboardPerfMetricsSummary,
  getPerfMetricsSummary,
} from '@/features/performance-metrics/api'
import {
  formatLatency,
  formatThroughput,
  formatUptimePct,
} from '@/features/performance-metrics/lib/format'
import { outcomeRateColumns } from '@/features/performance-metrics/lib/outcome-rates'
import type { PerfModelSummary } from '@/features/performance-metrics/types'

const PERFORMANCE_WINDOW_HOURS = 24
const TOP_MODEL_LIMIT = 5

type AveragedMetric = 'avg_latency_ms' | 'avg_tps' | 'success_rate'

function simpleAverage(
  rows: PerfModelSummary[],
  metric: AveragedMetric,
  isValid: (value: number) => boolean
): number {
  const values = rows.map((row) => Number(row[metric])).filter(isValid)
  if (values.length === 0) return NaN
  return values.reduce((sum, value) => sum + value, 0) / values.length
}

const isPositive = (value: number) => Number.isFinite(value) && value > 0

function rateTextClass(rate: number): string {
  if (!Number.isFinite(rate)) return 'text-muted-foreground'
  if (rate >= 99.9) return 'text-success'
  if (rate >= 99) return 'text-warning'
  return 'text-destructive'
}

/**
 * 面板对所有登录用户可见：管理端看全站汇总（含私有分组），用户端只看自己可用分组的汇总，
 * 不能整块改调管理员接口，否则普通用户会 403。
 */
export function PerformanceHealthPanel({
  isAdmin = false,
}: {
  isAdmin?: boolean
}) {
  const { t } = useTranslation()
  const outcomeColumns = outcomeRateColumns(t)
  const query = useQuery({
    queryKey: [
      isAdmin ? 'dashboard-perf-metrics-summary' : 'perf-metrics-summary',
      PERFORMANCE_WINDOW_HOURS,
    ],
    queryFn: async () => {
      const load = isAdmin
        ? getDashboardPerfMetricsSummary
        : getPerfMetricsSummary
      const result = await load(PERFORMANCE_WINDOW_HOURS, { inlineError: true })
      if (!result.success) throw new Error('Failed to load')
      return result
    },
    staleTime: 60 * 1000,
    retry: false,
    meta: { handlesServerError: true },
  })

  const models = useMemo(() => query.data?.data.models ?? [], [query.data])
  const summary = useMemo(
    () => ({
      latency: Math.round(simpleAverage(models, 'avg_latency_ms', isPositive)),
      throughput: simpleAverage(models, 'avg_tps', isPositive),
      successRate: simpleAverage(models, 'success_rate', Number.isFinite),
    }),
    [models]
  )

  return (
    <section className='@container h-full overflow-hidden rounded-lg border'>
      <div className='flex min-h-11 flex-wrap items-center gap-x-2 gap-y-0.5 border-b px-4 py-2 sm:px-5'>
        <HeartPulse
          className='text-muted-foreground/60 size-4 shrink-0'
          aria-hidden='true'
        />
        <h2 className='text-sm font-semibold'>{t('Performance health')}</h2>
        <span className='text-muted-foreground text-xs'>
          {t('Performance metrics for the last 24 hours')}
        </span>
      </div>

      <div className='space-y-4 p-3 sm:p-5'>
        <StatGroup
          aria-label={t('Performance health')}
          loading={query.isPending}
          error={query.isError}
          onRetry={() => void query.refetch()}
          retrying={query.isFetching}
          items={[
            {
              key: 'availability',
              label: t('Availability'),
              icon: HeartPulse,
              value: { text: formatUptimePct(summary.successRate) },
              valueClassName: rateTextClass(summary.successRate),
            },
            {
              key: 'latency',
              label: t('Average latency'),
              icon: Timer,
              value: { text: formatLatency(summary.latency) },
            },
            {
              key: 'throughput',
              label: t('Throughput'),
              icon: Gauge,
              value: { text: formatThroughput(summary.throughput) },
            },
          ]}
        />

        {!query.isError && models.length > 0 && (
          <div>
            <h3 className='text-muted-foreground mb-2 text-xs font-medium'>
              {t('Top models by traffic')}
            </h3>
            {/* 面板窄时只留模型名和可用率，分项比例等面板够宽再显示 */}
            <table className='w-full table-fixed text-xs'>
              <thead className='text-muted-foreground'>
                <tr>
                  <th className='py-1 text-start font-medium'>{t('Model')}</th>
                  <th className='w-24 py-1 text-end font-medium'>
                    {t('Availability')}
                  </th>
                  {outcomeColumns.map(({ key, label }) => (
                    <th
                      key={key}
                      className='hidden w-24 py-1 text-end font-medium @xl:table-cell'
                    >
                      {label}
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {models.slice(0, TOP_MODEL_LIMIT).map((model) => (
                  <tr key={model.model_name} className='border-t'>
                    <td className='py-1.5 pe-3 font-mono break-words'>
                      {model.model_name}
                    </td>
                    <td
                      className={cn(
                        'py-1.5 text-end font-semibold tabular-nums',
                        rateTextClass(model.success_rate)
                      )}
                    >
                      {formatUptimePct(model.success_rate)}
                    </td>
                    {outcomeColumns.map(({ key }) => (
                      <td
                        key={key}
                        className='hidden py-1.5 text-end tabular-nums @xl:table-cell'
                      >
                        {formatUptimePct(model[key])}
                      </td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>
    </section>
  )
}
