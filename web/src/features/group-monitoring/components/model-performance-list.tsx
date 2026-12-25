import { useState, type ReactNode } from 'react'
import { ChevronDown } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import { formatUptimePct } from '@/features/performance-metrics/lib/format'
import { outcomeRateColumns } from '@/features/performance-metrics/lib/outcome-rates'
import {
  formatCacheHitRate,
  formatMetricTime,
  formatMetricTps,
  modelTimelineSlots,
  performanceTextColor,
} from '../lib/model-performance'
import type { MonitoringModel, MonitoringModelsResult } from '../types'
import { TimelineBar } from './timeline-bar'

// 内容区够宽时一行一个模型、各列对齐；不够宽时同一份结构排成卡片。
const WIDE_COLUMNS =
  '@4xl/content:grid-cols-[minmax(0,1fr)_5.5rem_5.5rem_6rem_6rem_minmax(8rem,16rem)_2rem] @4xl/content:gap-x-4'

function clock(seconds: number): string {
  return new Date(seconds * 1000).toLocaleTimeString([], {
    hour: '2-digit',
    minute: '2-digit',
    hour12: false,
  })
}

function slotTitle(start: number, end: number): string {
  const date = new Date(start * 1000).toLocaleDateString([], {
    month: '2-digit',
    day: '2-digit',
  })
  return `${date} ${clock(start)} – ${clock(end)}`
}

export function ModelPerformanceList({
  models,
  window,
}: {
  models: MonitoringModel[]
  window: MonitoringModelsResult
}) {
  const { t } = useTranslation()
  return (
    <div className='min-w-0'>
      <div
        aria-hidden='true'
        className={cn(
          'text-muted-foreground hidden border-b pb-2 text-end text-xs @4xl/content:grid',
          WIDE_COLUMNS
        )}
      >
        <span className='text-start'>{t('Model')}</span>
        <span>{t('Availability')}</span>
        <span>{t('First token')}</span>
        <span>{t('Throughput')}</span>
        <span>{t('Cache hit')}</span>
        <span className='text-start'>{t('Trend')}</span>
      </div>
      <ul className='grid grid-cols-1 gap-2 @2xl/content:grid-cols-2 @4xl/content:grid-cols-1 @4xl/content:gap-0 @4xl/content:divide-y'>
        {models.map((model) => (
          <ModelItem key={model.model_name} model={model} window={window} />
        ))}
      </ul>
    </div>
  )
}

function Metric({
  label,
  children,
  className,
}: {
  label: string
  children: ReactNode
  className?: string
}) {
  return (
    <div className={cn('min-w-0 @4xl/content:text-end', className)}>
      <dt className='text-muted-foreground text-xs @4xl/content:sr-only'>
        {label}
      </dt>
      <dd className='text-sm whitespace-nowrap tabular-nums'>{children}</dd>
    </div>
  )
}

function ModelItem({
  model,
  window,
}: {
  model: MonitoringModel
  window: MonitoringModelsResult
}) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const outcomeColumns = outcomeRateColumns(t)
  const slots = modelTimelineSlots(model.series, window)

  return (
    <li
      className={cn(
        'bg-background/60 grid min-w-0 grid-cols-3 content-start items-center gap-x-3 gap-y-2.5 rounded-md border p-3 @4xl/content:rounded-none @4xl/content:border-x-0 @4xl/content:border-b-0 @4xl/content:bg-transparent @4xl/content:px-0 @4xl/content:py-2',
        WIDE_COLUMNS
      )}
    >
      <div className='col-span-2 min-w-0 self-start text-sm font-medium [overflow-wrap:anywhere] @4xl/content:col-span-1 @4xl/content:self-center'>
        {model.model_name}
      </div>
      <dl className='contents'>
        <Metric
          label={t('Availability')}
          className='self-start text-end @4xl/content:self-center'
        >
          <span
            className='font-semibold'
            style={{ color: performanceTextColor(model.success_rate) }}
          >
            {model.success_rate.toFixed(2)}%
          </span>
        </Metric>
        <Metric label={t('First token')}>
          {formatMetricTime(model.avg_ttft_ms)}
        </Metric>
        <Metric label={t('Throughput')}>
          {formatMetricTps(model.avg_tps)}
        </Metric>
        <Metric label={t('Cache hit')}>
          {formatCacheHitRate(model.cache_hit_rate)}
        </Metric>
      </dl>
      <div className='col-span-full min-w-0 @4xl/content:col-span-1'>
        <TimelineBar
          className='h-4'
          aria-label={`${model.model_name} · ${t('Trend')}`}
          rates={slots.map((slot) => slot.point?.success_rate)}
          describe={(index) => {
            const { ts, end, point } = slots[index]
            const title = slotTitle(ts, end)
            if (!point) return { title, lines: [t('No data')] }
            return {
              title,
              lines: [
                `${t('Availability')}: ${point.success_rate.toFixed(2)}%`,
                `${t('First token')}: ${formatMetricTime(point.avg_ttft_ms)}`,
                `${t('Latency')}: ${formatMetricTime(point.avg_latency_ms)}`,
                `${t('Throughput')}: ${formatMetricTps(point.avg_tps)}`,
                ...outcomeColumns.map(
                  ({ key, label }) => `${label}: ${formatUptimePct(point[key])}`
                ),
              ],
            }
          }}
        />
      </div>
      <Button
        type='button'
        variant='ghost'
        size='sm'
        className='text-muted-foreground col-span-full -mb-1.5 h-8 justify-self-start px-2 text-xs @4xl/content:col-span-1 @4xl/content:mb-0 @4xl/content:w-8 @4xl/content:px-0'
        aria-expanded={open}
        aria-label={`${model.model_name} · ${t('Details')}`}
        onClick={() => setOpen((value) => !value)}
      >
        <span className='@4xl/content:sr-only'>{t('Details')}</span>
        <ChevronDown
          className={cn('transition-transform', open && 'rotate-180')}
          aria-hidden='true'
        />
      </Button>
      {open && (
        <dl className='bg-muted/50 col-span-full flex flex-wrap gap-x-6 gap-y-1.5 rounded-md px-3 py-2 text-xs'>
          {[
            {
              key: 'latency',
              label: t('Latency'),
              value: formatMetricTime(model.avg_latency_ms),
            },
            ...outcomeColumns.map(({ key, label }) => ({
              key,
              label,
              value: formatUptimePct(model[key]),
            })),
          ].map((item) => (
            <div key={item.key} className='flex gap-2'>
              <dt className='text-muted-foreground'>{item.label}</dt>
              <dd className='font-medium tabular-nums'>{item.value}</dd>
            </div>
          ))}
        </dl>
      )}
    </li>
  )
}
