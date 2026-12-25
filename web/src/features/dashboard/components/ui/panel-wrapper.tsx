import { type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Skeleton } from '@/components/ui/skeleton'
import { InlineError } from '@/components/inline-error'

interface PanelWrapperProps {
  title: ReactNode
  loading?: boolean
  /** 加载失败：显示错误和重试，不当成空数据 */
  error?: boolean
  onRetry?: () => void
  retrying?: boolean
  empty?: boolean
  emptyMessage?: string
  height?: string
  headerActions?: ReactNode
  children?: ReactNode
}

export function PanelWrapper(props: PanelWrapperProps) {
  const { t } = useTranslation()
  const height = props.height ?? 'h-64'

  let body: ReactNode
  if (props.loading) {
    body = <Skeleton className={`w-full ${height}`} />
  } else if (props.error) {
    body = <InlineError onRetry={props.onRetry} retrying={props.retrying} />
  } else if (props.empty) {
    body = (
      <p className='text-muted-foreground py-6 text-center text-sm'>
        {props.emptyMessage ?? t('No data available')}
      </p>
    )
  } else {
    body = props.children
  }

  return (
    <section className='h-full overflow-hidden rounded-lg border'>
      <div className='flex min-h-11 items-center justify-between gap-2 border-b px-4 py-2 sm:px-5'>
        <h2 className='min-w-0 text-sm font-semibold'>{props.title}</h2>
        {props.headerActions}
      </div>
      <div className='p-3 sm:p-5'>{body}</div>
    </section>
  )
}
