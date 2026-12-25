import type { ReactNode } from 'react'
import { useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { Badge } from '@/components/ui/badge'
import { Skeleton } from '@/components/ui/skeleton'
import { EditorSheet } from '@/components/editor-sheet'
import { InlineError } from '@/components/inline-error'
import { StatGroup } from '@/components/stat-group'
import { fetchAdminGroupDetail } from '../api'
import {
  groupHistoryOptions,
  MONITORING_QUERY_KEY,
} from '../hooks/use-monitoring-data'
import { groupAvailability, groupLevel } from '../lib/group-status'
import {
  formatCacheHitRate,
  formatMetricTime,
  levelTextColor,
  performanceTextColor,
  RATE_LEVEL_LABEL_KEY,
} from '../lib/model-performance'
import type { ChannelStat, GroupSummary } from '../types'
import { AvailabilityCacheChart } from './availability-cache-chart'
import { StatusTimeline } from './status-timeline'

// common.ChannelStatusEnabled
const CHANNEL_STATUS_ENABLED = 1

function formatPercentRate(rate: number | null | undefined): string {
  return rate != null && rate >= 0 ? `${rate.toFixed(1)}%` : '—'
}

function formatUpdatedAt(seconds: number | null | undefined): string {
  if (!seconds) return '—'
  return new Date(seconds * 1000).toLocaleString([], {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    hour12: false,
  })
}

/** 可用率低的在前，没有样本的渠道排最后 */
function byAvailability(a: ChannelStat, b: ChannelStat): number {
  const rate = (channel: ChannelStat) =>
    channel.availability_rate != null && channel.availability_rate >= 0
      ? channel.availability_rate
      : 101
  return rate(a) - rate(b)
}

/** 管理端专用：分组的历史走势和各渠道表现 */
export function GroupDetailPanel({
  group,
  onClose,
}: {
  group: GroupSummary
  onClose: () => void
}) {
  const { t } = useTranslation()
  const history = useQuery(groupHistoryOptions(true, group.group_name))
  const detail = useQuery({
    queryKey: [...MONITORING_QUERY_KEY, 'detail', group.group_name],
    queryFn: () => fetchAdminGroupDetail(group.group_name),
    retry: 1,
    meta: { handlesServerError: true },
  })
  const level = groupLevel(group)
  const channels = [...(detail.data?.channel_stats ?? [])].sort(byAvailability)

  return (
    <EditorSheet
      open
      onOpenChange={(open) => {
        if (!open) onClose()
      }}
      // 弹层在 body 下，状态颜色变量要靠这个 class 取得
      className='monitoring-dashboard'
      title={
        <span className='[overflow-wrap:anywhere]'>{group.group_name}</span>
      }
      description={
        <span style={{ color: levelTextColor(level) }}>
          {t(RATE_LEVEL_LABEL_KEY[level])}
        </span>
      }
    >
      <div className='space-y-6'>
        <StatGroup
          aria-label={t('Group detail')}
          items={[
            {
              key: 'availability',
              label: t('Availability'),
              value: { text: formatPercentRate(groupAvailability(group)) },
            },
            {
              key: 'first-token',
              label: t('First token'),
              value: {
                text: formatMetricTime(
                  group.avg_frt ?? group.first_response_time
                ),
              },
            },
            {
              key: 'cache',
              label: t('Cache hit'),
              value: { text: formatCacheHitRate(group.cache_hit_rate) },
            },
          ]}
        />

        <Section title={t('Status timeline')}>
          {history.isPending ? (
            <Skeleton className='h-72 w-full' />
          ) : history.data ? (
            <div className='space-y-4'>
              <div className='space-y-1.5'>
                <StatusTimeline
                  history={history.data.history}
                  segmentCount={60}
                />
                <p className='text-muted-foreground text-xs'>
                  {t('Left → right: old → new')}
                </p>
              </div>
              <div className='rounded-lg border p-3'>
                <AvailabilityCacheChart
                  history={history.data.history}
                  intervalMinutes={history.data.intervalMinutes}
                />
              </div>
            </div>
          ) : (
            <InlineError
              message={t('Failed to load timeline')}
              onRetry={() => void history.refetch()}
              retrying={history.isFetching}
            />
          )}
        </Section>

        <Section title={t('Channels')}>
          <div className='text-muted-foreground mb-3 space-y-0.5 text-xs'>
            <p>
              {t('Interrupted after output')}:{' '}
              <span className='text-foreground font-medium tabular-nums'>
                {detail.data?.interrupted_after_output ??
                  group.interrupted_after_output ??
                  0}
              </span>
            </p>
            <p>
              {t(
                'Streams interrupted after content was delivered, billed for the delivered part and counted as successes in availability'
              )}
            </p>
          </div>
          {detail.isPending ? (
            <div className='space-y-2'>
              {[0, 1, 2].map((i) => (
                <Skeleton key={i} className='h-16 w-full' />
              ))}
            </div>
          ) : detail.isError && !detail.data ? (
            <InlineError
              onRetry={() => void detail.refetch()}
              retrying={detail.isFetching}
            />
          ) : channels.length === 0 ? (
            <p className='text-muted-foreground py-6 text-center text-sm'>
              {t('No channel data')}
            </p>
          ) : (
            <ul className='divide-y rounded-lg border'>
              {channels.map((channel) => (
                <ChannelItem key={channel.channel_id} channel={channel} />
              ))}
            </ul>
          )}
        </Section>
      </div>
    </EditorSheet>
  )
}

function Section({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section>
      <h3 className='mb-2 text-sm font-semibold'>{title}</h3>
      {children}
    </section>
  )
}

function ChannelItem({ channel }: { channel: ChannelStat }) {
  const { t } = useTranslation()
  const enabled = channel.channel_status === CHANNEL_STATUS_ENABLED
  const metrics = [
    {
      label: t('Availability'),
      value: formatPercentRate(channel.availability_rate),
      color: performanceTextColor(channel.availability_rate),
    },
    { label: t('First token'), value: formatMetricTime(channel.avg_frt) },
    {
      label: t('Cache hit'),
      value: formatCacheHitRate(channel.cache_hit_rate),
    },
    {
      label: t('Interrupted after output'),
      value: String(channel.interrupted_after_output ?? 0),
    },
    { label: t('Updated'), value: formatUpdatedAt(channel.updated_at) },
  ]
  return (
    <li className='space-y-2 px-3 py-3'>
      <div className='flex flex-wrap items-center gap-x-2 gap-y-1 text-sm'>
        <span className='text-muted-foreground tabular-nums'>
          #{channel.channel_id}
        </span>
        <span className='min-w-0 font-medium [overflow-wrap:anywhere]'>
          {channel.channel_name || '—'}
        </span>
        <Badge variant={enabled ? 'secondary' : 'outline'}>
          {enabled ? t('Enabled') : t('Disabled')}
        </Badge>
      </div>
      <dl className='flex flex-wrap gap-x-5 gap-y-1 text-xs'>
        {metrics.map((metric) => (
          <div key={metric.label} className='flex gap-1.5'>
            <dt className='text-muted-foreground'>{metric.label}</dt>
            <dd
              className='font-medium tabular-nums'
              style={{ color: metric.color }}
            >
              {metric.value}
            </dd>
          </div>
        ))}
      </dl>
    </li>
  )
}
