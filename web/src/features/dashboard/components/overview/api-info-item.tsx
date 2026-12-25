import { Zap, ExternalLink, Gauge } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { getBgColorClass } from '@/lib/colors'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import { CopyButton } from '@/components/copy-button'
import { StatusBadge } from '@/components/status-badge'
import {
  getLatencyColorClass,
  openExternalSpeedTest,
} from '@/features/dashboard/lib/api-info'
import type { ApiInfoItem, PingStatus } from '@/features/dashboard/types'

interface ApiInfoItemProps {
  item: ApiInfoItem
  status: PingStatus
  onTest: (url: string) => void
}

export function ApiInfoItemComponent(props: ApiInfoItemProps) {
  const { t } = useTranslation()
  const item = props.item
  const status = props.status

  return (
    <div className='hover:bg-muted/40 flex flex-wrap items-center justify-between gap-x-3 gap-y-1 px-3 py-2.5 transition-colors sm:px-5 sm:py-3'>
      <div className='flex min-w-0 flex-[1_1_12rem] items-start gap-2 sm:gap-3'>
        <span
          className={cn(
            'mt-1.5 inline-block size-2 shrink-0 rounded-full',
            getBgColorClass(item.color)
          )}
        />

        <div className='flex min-w-0 flex-1 flex-col gap-0.5'>
          <span className='text-sm font-semibold break-words'>
            {item.route}
          </span>
          {item.description && (
            <span className='text-muted-foreground text-xs break-words'>
              {item.description}
            </span>
          )}
          <span className='text-muted-foreground font-mono text-xs break-all'>
            {item.url}
          </span>
        </div>
      </div>

      <div className='ms-auto flex shrink-0 items-center gap-2'>
        <div className='flex items-center'>
          {status.testing && (
            <StatusBadge
              label={t('Testing...')}
              variant='warning'
              className='animate-pulse'
              copyable={false}
            />
          )}
          {status.latency !== null && !status.testing && (
            <StatusBadge
              variant='success'
              label={`${status.latency}${t('ms')}`}
              className={cn(
                'font-mono font-medium',
                getLatencyColorClass(status.latency)
              )}
              copyable={false}
            />
          )}
          {status.error && (
            <StatusBadge label={t('N/A')} variant='neutral' copyable={false} />
          )}
        </div>

        <div className='flex items-center gap-0.5'>
          <Button
            variant='ghost'
            size='sm'
            onClick={() => props.onTest(item.url)}
            disabled={status.testing}
            className='size-7 p-0'
            title={t('Test Latency')}
            aria-label={t('Test Latency')}
          >
            <Zap
              className={cn('size-3.5', status.testing && 'animate-pulse')}
            />
          </Button>

          <Button
            variant='ghost'
            size='sm'
            onClick={() => openExternalSpeedTest(item.url)}
            className='size-7 p-0'
            title={t('External Speed Test')}
            aria-label={t('External Speed Test')}
          >
            <Gauge className='size-3.5' />
          </Button>

          <CopyButton
            value={item.url}
            variant='ghost'
            size='sm'
            className='size-7 p-0'
            iconClassName='size-3.5'
            tooltip={t('Copy URL')}
            aria-label={t('Copy URL')}
          />

          <Button
            variant='ghost'
            size='sm'
            asChild
            className='size-7 p-0'
            title={t('Open in New Tab')}
          >
            <a
              href={item.url}
              target='_blank'
              rel='noreferrer'
              aria-label={t('Open in New Tab')}
            >
              <ExternalLink className='size-3.5' />
            </a>
          </Button>
        </div>
      </div>
    </div>
  )
}
