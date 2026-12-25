import { AlertTriangle, RefreshCw } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'

type InlineErrorProps = {
  /** 出了什么问题；默认「加载失败」 */
  message?: string
  onRetry?: () => void
  retrying?: boolean
  className?: string
}

/**
 * eflow: 卡片、表单小块里的加载失败提示（整页 / 整表用 ErrorState）。
 * 失败不能显示成 0 或「暂无数据」。
 */
export function InlineError(props: InlineErrorProps) {
  const { t } = useTranslation()
  return (
    <div
      role='alert'
      className={cn(
        'flex flex-wrap items-center gap-x-3 gap-y-2 text-sm',
        props.className
      )}
    >
      <span className='text-destructive inline-flex min-w-0 items-center gap-2'>
        <AlertTriangle className='size-4 shrink-0' aria-hidden='true' />
        <span className='min-w-0 break-words'>
          {props.message ?? t('Failed to load')}
        </span>
      </span>
      {props.onRetry && (
        <Button
          type='button'
          variant='outline'
          size='sm'
          disabled={props.retrying}
          onClick={props.onRetry}
        >
          <RefreshCw
            className={cn('size-3.5', props.retrying && 'animate-spin')}
          />
          {t('Retry')}
        </Button>
      )}
    </div>
  )
}
