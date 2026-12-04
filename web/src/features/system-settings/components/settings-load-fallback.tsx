import { useTranslation } from 'react-i18next'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'

type SettingsLoadFallbackProps = {
  /** 设置数据加载失败（而不是还在路上）。 */
  failed: boolean
  onRetry: () => void
}

const FIELD_ROWS = [0, 1, 2, 3]

/**
 * 系统设置数据还没到时各分区统一显示的占位：加载中是骨架屏，加载失败是错误提示和重试。
 * 数据没到之前不渲染表单，避免把默认值当成已保存的值展示出来、甚至被保存回去。
 */
export function SettingsLoadFallback({
  failed,
  onRetry,
}: SettingsLoadFallbackProps) {
  const { t } = useTranslation()

  if (failed) {
    return (
      <div
        role='alert'
        className='flex flex-col items-center justify-center gap-3 py-12'
      >
        <p className='text-muted-foreground text-sm'>
          {t('Failed to load settings')}
        </p>
        <Button type='button' variant='outline' size='sm' onClick={onRetry}>
          {t('Retry')}
        </Button>
      </div>
    )
  }

  return (
    <div
      role='status'
      aria-busy='true'
      aria-label={t('Loading settings...')}
      className='mx-auto w-full max-w-[1600px] min-w-0 space-y-4'
    >
      <div className='flex gap-2'>
        <Skeleton className='h-8 w-24' />
        <Skeleton className='h-8 w-28' />
        <Skeleton className='h-8 w-20' />
        <Skeleton className='h-8 w-24' />
      </div>
      <div className='border-border/70 bg-card/60 space-y-6 rounded-lg border p-4 shadow-xs sm:p-5'>
        <div className='space-y-2'>
          <Skeleton className='h-4 w-40' />
          <Skeleton className='h-4 w-72 max-w-full' />
        </div>
        {FIELD_ROWS.map((row) => (
          <div key={row} className='space-y-2'>
            <Skeleton className='h-4 w-32' />
            <Skeleton className='h-9 w-full' />
            <Skeleton className='h-3 w-64 max-w-full' />
          </div>
        ))}
        <Skeleton className='h-9 w-28' />
      </div>
    </div>
  )
}
