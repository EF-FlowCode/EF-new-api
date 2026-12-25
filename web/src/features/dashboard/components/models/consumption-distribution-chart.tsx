import { useEffect, useMemo, useState } from 'react'
import { VChart } from '@visactor/react-vchart'
import {
  AreaChart,
  BarChart3,
  Coins,
  DollarSign,
  Hash,
  WalletCards,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import type { TimeGranularity } from '@/lib/time'
import { VCHART_OPTION } from '@/lib/vchart'
import { Skeleton } from '@/components/ui/skeleton'
import { Segmented, type SegmentedOption } from '@/components/segmented'
import { processChartData } from '@/features/dashboard/lib'
import type { ChartMetric } from '@/features/dashboard/lib/charts'
import type {
  ConsumptionDistributionChartType,
  QuotaDataItem,
} from '@/features/dashboard/types'
import { useVChartTheme } from './use-vchart-theme'

const METRIC_STORAGE_KEY = 'eflow:dashboard.consumption.metric'

const METRIC_TITLES: Record<ChartMetric, string> = {
  quota: 'Quota Distribution',
  tokens: 'Token Distribution',
  requests: 'Request Distribution',
}

function readSavedMetric(): ChartMetric {
  try {
    const saved = localStorage.getItem(METRIC_STORAGE_KEY)
    if (saved === 'tokens' || saved === 'requests' || saved === 'quota')
      return saved
  } catch {
    // Storage can be unavailable in private browsing or restricted contexts.
  }
  return 'quota'
}

interface ConsumptionDistributionChartProps {
  data: QuotaDataItem[]
  loading?: boolean
  timeGranularity: TimeGranularity
  defaultChartType: ConsumptionDistributionChartType
  onChartTypeChange?: (value: ConsumptionDistributionChartType) => void
}

export function ConsumptionDistributionChart(
  props: ConsumptionDistributionChartProps
) {
  const { t } = useTranslation()
  const { ready, theme } = useVChartTheme()
  const [chartType, setChartType] = useState(props.defaultChartType)
  const [metric, setMetric] = useState<ChartMetric>(readSavedMetric)

  useEffect(() => {
    try {
      localStorage.setItem(METRIC_STORAGE_KEY, metric)
    } catch {
      // Keep the in-memory preference when persistence is unavailable.
    }
  }, [metric])

  const chartData = useMemo(
    () => processChartData(props.data, props.timeGranularity, t, metric),
    [props.data, props.timeGranularity, t, metric]
  )
  const spec = chartType === 'bar' ? chartData.spec_line : chartData.spec_area

  const metricOptions: SegmentedOption<ChartMetric>[] = [
    { value: 'quota', label: t('Quota'), icon: DollarSign },
    { value: 'tokens', label: t('Tokens'), icon: Coins },
    { value: 'requests', label: t('Requests'), icon: Hash },
  ]
  const typeOptions: SegmentedOption<ConsumptionDistributionChartType>[] = [
    { value: 'bar', label: t('Bar Chart'), icon: BarChart3 },
    { value: 'area', label: t('Area Chart'), icon: AreaChart },
  ]

  return (
    <section className='overflow-hidden rounded-lg border'>
      <div className='flex flex-wrap items-center justify-between gap-x-4 gap-y-2 border-b px-4 py-3 sm:px-5'>
        <div className='flex min-w-0 flex-wrap items-center gap-x-2 gap-y-0.5'>
          <WalletCards
            className='text-muted-foreground/60 size-4 shrink-0'
            aria-hidden='true'
          />
          <h2 className='text-sm font-semibold'>{t(METRIC_TITLES[metric])}</h2>
          {!props.loading && (
            <span className='text-muted-foreground text-xs tabular-nums'>
              {t('Total:')} {chartData.totalQuotaDisplay}
            </span>
          )}
        </div>
        <div className='flex max-w-full flex-wrap items-center gap-2'>
          <Segmented
            aria-label={t('Metric')}
            value={metric}
            options={metricOptions}
            onChange={setMetric}
          />
          <Segmented
            aria-label={t('Chart type')}
            value={chartType}
            options={typeOptions}
            onChange={(value) => {
              setChartType(value)
              props.onChartTypeChange?.(value)
            }}
          />
        </div>
      </div>

      <div className='h-[300px] p-2 sm:h-96'>
        {props.loading || !ready ? (
          <Skeleton className='h-full w-full' />
        ) : (
          <VChart
            key={`${chartType}-${theme}`}
            spec={{ ...spec, theme, background: 'transparent' }}
            option={VCHART_OPTION}
          />
        )}
      </div>
    </section>
  )
}
