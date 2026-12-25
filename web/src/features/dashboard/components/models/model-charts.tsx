import { useMemo, useState } from 'react'
import { VChart } from '@visactor/react-vchart'
import { PieChart as PieChartIcon } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import type { TimeGranularity } from '@/lib/time'
import { VCHART_OPTION } from '@/lib/vchart'
import { Skeleton } from '@/components/ui/skeleton'
import { Segmented } from '@/components/segmented'
import { MODEL_ANALYTICS_CHART_OPTIONS } from '@/features/dashboard/constants'
import { processChartData } from '@/features/dashboard/lib'
import type {
  ModelAnalyticsChartTab,
  QuotaDataItem,
} from '@/features/dashboard/types'
import { useVChartTheme } from './use-vchart-theme'

const CHART_SPEC_KEYS = {
  trend: 'spec_model_line',
  proportion: 'spec_pie',
  top: 'spec_rank_bar',
} as const satisfies Record<ModelAnalyticsChartTab, string>

interface ModelChartsProps {
  data: QuotaDataItem[]
  loading?: boolean
  timeGranularity: TimeGranularity
  defaultChartTab: ModelAnalyticsChartTab
  onChartTabChange?: (value: ModelAnalyticsChartTab) => void
}

export function ModelCharts(props: ModelChartsProps) {
  const { t } = useTranslation()
  const { ready, theme } = useVChartTheme()
  const [activeTab, setActiveTab] = useState(props.defaultChartTab)

  const chartData = useMemo(
    () => processChartData(props.data, props.timeGranularity, t),
    [props.data, props.timeGranularity, t]
  )
  const spec = chartData[CHART_SPEC_KEYS[activeTab]]

  return (
    <section className='overflow-hidden rounded-lg border'>
      <div className='flex flex-wrap items-center justify-between gap-x-4 gap-y-2 border-b px-4 py-3 sm:px-5'>
        <div className='flex min-w-0 flex-wrap items-center gap-x-2 gap-y-0.5'>
          <PieChartIcon
            className='text-muted-foreground/60 size-4 shrink-0'
            aria-hidden='true'
          />
          <h2 className='text-sm font-semibold'>{t('Calls by model')}</h2>
          {!props.loading && (
            <span className='text-muted-foreground text-xs tabular-nums'>
              {t('Total:')} {chartData.totalCountDisplay}
            </span>
          )}
        </div>
        <Segmented
          aria-label={t('Chart type')}
          value={activeTab}
          options={MODEL_ANALYTICS_CHART_OPTIONS.map((option) => ({
            value: option.value,
            label: t(option.labelKey),
          }))}
          onChange={(value) => {
            setActiveTab(value)
            props.onChartTabChange?.(value)
          }}
        />
      </div>

      <div className='h-[300px] p-2 sm:h-96'>
        {props.loading || !ready ? (
          <Skeleton className='h-full w-full' />
        ) : (
          <VChart
            key={`${activeTab}-${theme}`}
            spec={{ ...spec, theme, background: 'transparent' }}
            option={VCHART_OPTION}
          />
        )}
      </div>
    </section>
  )
}
