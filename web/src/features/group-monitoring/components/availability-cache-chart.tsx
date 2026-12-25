import { useMemo } from 'react'
import { VChart } from '@visactor/react-vchart'
import { useTranslation } from 'react-i18next'
import { VCHART_OPTION } from '@/lib/vchart'
import { useVChartTheme } from '@/features/dashboard/components/models/use-vchart-theme'
import type { HistoryPoint } from '../types'

type SeriesKey = 'availability' | 'cache'

type AlignedPoint = {
  time: string
  value: number
  type: SeriesKey
}

const CHART_HEIGHT = 260

function alignAndFillHistory(
  history: HistoryPoint[],
  intervalMinutes: number
): AlignedPoint[] {
  if (history.length === 0) return []

  const sorted = [...history].sort((a, b) => a.recorded_at - b.recorded_at)
  const startMs = sorted[0].recorded_at * 1000
  const endMs = sorted[sorted.length - 1].recorded_at * 1000
  const stepMs = (intervalMinutes || 5) * 60 * 1000

  const byTime: Record<number, HistoryPoint> = {}
  for (const h of sorted) {
    const aligned = Math.round((h.recorded_at * 1000) / stepMs) * stepMs
    byTime[aligned] = h
  }

  const result: AlignedPoint[] = []
  let lastAvail: number | null = null
  let lastCache: number | null = null

  for (let t = startMs; t <= endMs; t += stepMs) {
    const aligned = Math.round(t / stepMs) * stepMs
    const entry = byTime[aligned]
    if (entry) {
      if (entry.availability_rate != null && entry.availability_rate >= 0) {
        lastAvail = entry.availability_rate
      }
      if (entry.cache_hit_rate != null && entry.cache_hit_rate >= 0) {
        lastCache = entry.cache_hit_rate
      }
    }
    const time = new Date(aligned).toLocaleTimeString([], {
      hour: '2-digit',
      minute: '2-digit',
      hour12: false,
    })
    if (lastAvail !== null) {
      result.push({ time, value: lastAvail, type: 'availability' })
    }
    if (lastCache !== null) {
      result.push({ time, value: lastCache, type: 'cache' })
    }
  }

  return result
}

export function AvailabilityCacheChart({
  history,
  intervalMinutes,
}: {
  history: HistoryPoint[]
  intervalMinutes: number
}) {
  const { t } = useTranslation()
  const { ready, theme } = useVChartTheme()

  const points = useMemo(
    () => alignAndFillHistory(history, intervalMinutes),
    [history, intervalMinutes]
  )

  if (points.length === 0) {
    return (
      <div
        style={{ height: CHART_HEIGHT }}
        className='text-muted-foreground flex items-center justify-center text-sm'
      >
        {t('No history yet')}
      </div>
    )
  }
  if (!ready) return <div style={{ height: CHART_HEIGHT }} />

  const labels: Record<SeriesKey, string> = {
    availability: t('Availability'),
    cache: t('Cache hit'),
  }
  const lowest = Math.min(...points.map((point) => point.value))
  const formatDatum = (datum: AlignedPoint) => `${datum.value.toFixed(1)}%`
  const tooltipContent = [
    { key: (datum: AlignedPoint) => datum.type, value: formatDatum },
  ]

  const spec = {
    type: 'line' as const,
    data: [
      {
        id: 'history',
        values: points.map((point) => ({ ...point, type: labels[point.type] })),
      },
    ],
    xField: 'time',
    yField: 'value',
    seriesField: 'type',
    height: CHART_HEIGHT,
    background: 'transparent',
    padding: { top: 12, bottom: 24, left: 8, right: 8 },
    line: { style: { lineWidth: 2, curveType: 'monotone' } },
    point: { visible: false },
    axes: [
      { orient: 'bottom', label: { autoHide: true, style: { fontSize: 12 } } },
      {
        orient: 'left',
        min: Math.max(0, Math.floor(lowest / 5) * 5 - 5),
        max: 100,
        label: {
          formatMethod: (value: number) => `${value}%`,
          style: { fontSize: 12 },
        },
      },
    ],
    legends: { visible: true, orient: 'top', position: 'start' },
    tooltip: {
      mark: { content: tooltipContent },
      dimension: { content: tooltipContent },
    },
    crosshair: { xField: { visible: true, line: { type: 'line' } } },
  }

  return <VChart key={theme} spec={spec} option={VCHART_OPTION} />
}
