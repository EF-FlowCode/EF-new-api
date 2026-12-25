import { useId } from 'react'
import { ChevronDown } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import {
  groupAvailability,
  groupLevel,
  sortModels,
  type GroupMatch,
} from '../lib/group-status'
import {
  formatCacheHitRate,
  formatMetricTime,
  levelColor,
  levelTextColor,
  RATE_LEVEL_LABEL_KEY,
} from '../lib/model-performance'
import type { GroupSummary, MonitoringModelsResult } from '../types'
import { ModelPerformanceList } from './model-performance-list'
import { GroupTimeline } from './status-timeline'

type GroupRowProps = {
  match: GroupMatch
  modelsWindow?: MonitoringModelsResult
  modelsFailed: boolean
  admin: boolean
  expanded: boolean
  onToggle: () => void
  onDetails: (group: GroupSummary) => void
}

/** 一个分组一行摘要，点整行展开看模型；时间线和「详情」按钮自己响应点击。 */
export function GroupRow(props: GroupRowProps) {
  const { t } = useTranslation()
  const panelId = useId()
  const { match, admin, expanded } = props
  const { group } = match
  const level = groupLevel(group)
  const availability = groupAvailability(group)

  return (
    <li className='min-w-0'>
      <div
        className={cn(
          'hover:bg-muted/40 relative grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-4 gap-y-2.5 px-3 py-3 transition-colors sm:px-4',
          admin
            ? '@3xl/content:grid-cols-[minmax(0,1fr)_5rem_5rem_minmax(10rem,18rem)_auto]'
            : '@3xl/content:grid-cols-[minmax(0,1fr)_5rem_5rem_minmax(10rem,18rem)]'
        )}
      >
        <div className='min-w-0'>
          <h3 className='text-sm font-semibold'>
            <button
              type='button'
              aria-expanded={expanded}
              aria-controls={panelId}
              onClick={props.onToggle}
              className='focus-visible:after:ring-ring flex w-full items-start gap-2 text-start outline-none after:absolute after:inset-0 focus-visible:after:ring-2 focus-visible:after:ring-inset'
            >
              <ChevronDown
                className={cn(
                  'text-muted-foreground mt-0.5 size-4 shrink-0 transition-transform',
                  !expanded && '-rotate-90'
                )}
                aria-hidden='true'
              />
              <span className='min-w-0 [overflow-wrap:anywhere]'>
                {group.group_name}
              </span>
            </button>
          </h3>
          <div className='text-muted-foreground mt-1 flex flex-wrap items-center gap-x-3 gap-y-1 ps-6 text-xs'>
            <span
              className='inline-flex items-center gap-1.5 font-medium'
              style={{ color: levelTextColor(level) }}
            >
              <span
                className='size-2 shrink-0 rounded-full'
                style={{
                  background:
                    level === 'none'
                      ? 'var(--muted-foreground)'
                      : levelColor(level),
                }}
                aria-hidden='true'
              />
              {t(RATE_LEVEL_LABEL_KEY[level])}
            </span>
            {group.group_ratio != null && (
              <span>
                {t('Group multiplier: {{ratio}}x', {
                  ratio: group.group_ratio,
                })}
              </span>
            )}
            {admin && group.total_channels != null && (
              <span className='tabular-nums'>
                {t('Channels')} {group.online_channels ?? 0}/
                {group.total_channels}
              </span>
            )}
          </div>
        </div>
        <dl className='contents'>
          <div className='self-start text-end @3xl/content:self-center'>
            <dt className='text-muted-foreground text-xs'>
              {t('Availability')}
            </dt>
            <dd
              className='text-sm font-semibold tabular-nums'
              style={{ color: levelTextColor(level) }}
            >
              {availability == null ? '—' : `${availability.toFixed(1)}%`}
            </dd>
          </div>
          <div className='hidden text-end @3xl/content:block'>
            <dt className='text-muted-foreground text-xs'>
              {t('First token')}
            </dt>
            <dd className='text-sm tabular-nums'>
              {formatMetricTime(group.avg_frt ?? group.first_response_time)}
            </dd>
          </div>
        </dl>
        <div
          className={cn(
            'relative z-10 min-w-0 @3xl/content:col-span-1',
            !admin && 'col-span-full'
          )}
        >
          <GroupTimeline admin={admin} groupName={group.group_name} />
        </div>
        {admin && (
          <Button
            type='button'
            variant='outline'
            size='sm'
            className='relative z-10'
            aria-label={`${group.group_name} · ${t('Details')}`}
            onClick={() => props.onDetails(group)}
          >
            {t('Details')}
          </Button>
        )}
      </div>
      {expanded && (
        <div
          id={panelId}
          className='bg-muted/20 space-y-3 border-t px-3 py-3 sm:px-4'
        >
          <GroupFacts group={group} />
          <GroupModels {...props} />
        </div>
      )}
    </li>
  )
}

function GroupFacts({ group }: { group: GroupSummary }) {
  const { t } = useTranslation()
  return (
    <dl className='text-muted-foreground flex flex-wrap gap-x-5 gap-y-1 text-xs'>
      <div className='flex gap-1.5 @3xl/content:hidden'>
        <dt>{t('First token')}</dt>
        <dd className='text-foreground tabular-nums'>
          {formatMetricTime(group.avg_frt ?? group.first_response_time)}
        </dd>
      </div>
      <div className='flex gap-1.5'>
        <dt>{t('Cache hit')}</dt>
        <dd className='text-foreground tabular-nums'>
          {formatCacheHitRate(group.cache_hit_rate)}
        </dd>
      </div>
      {group.updated_at ? (
        <div className='flex gap-1.5'>
          <dt>{t('Updated')}</dt>
          <dd className='text-foreground tabular-nums'>
            {new Date(group.updated_at * 1000).toLocaleTimeString([], {
              hour: '2-digit',
              minute: '2-digit',
              hour12: false,
            })}
          </dd>
        </div>
      ) : null}
    </dl>
  )
}

function GroupModels({ match, modelsWindow, modelsFailed }: GroupRowProps) {
  const { t } = useTranslation()
  const { models, modelTotal } = match
  if (!models || !modelsWindow) {
    return modelsFailed ? (
      <p className='text-destructive text-sm'>
        {t('Failed to load model monitoring data')}
      </p>
    ) : (
      <Skeleton className='h-16 w-full' />
    )
  }
  if (models.length === 0) {
    return (
      <p className='text-muted-foreground py-2 text-sm'>
        {t('No model samples in the last 24 hours')}
      </p>
    )
  }
  return (
    <div className='space-y-2'>
      <div className='flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1 text-xs'>
        <h4 className='font-medium'>
          {t('Model performance · Last 24 hours')}
        </h4>
        <span className='text-muted-foreground tabular-nums'>
          {models.length < modelTotal
            ? t('Showing {{shown}} of {{total}} models', {
                shown: models.length,
                total: modelTotal,
              })
            : t('{{count}} model(s)', { count: modelTotal })}
        </span>
      </div>
      <ModelPerformanceList models={sortModels(models)} window={modelsWindow} />
    </div>
  )
}
