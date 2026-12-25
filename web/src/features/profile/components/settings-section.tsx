import type { ReactNode } from 'react'
import { cn } from '@/lib/utils'

type SettingsSectionProps = {
  title: ReactNode
  /** 标题没说清的信息；不要重复标题 */
  description?: ReactNode
  /** 标题行右侧的操作 */
  action?: ReactNode
  children?: ReactNode
  className?: string
  contentClassName?: string
}

/** eflow: 钱包、个人资料、安全各标签共用的区块。 */
export function SettingsSection(props: SettingsSectionProps) {
  return (
    <section
      className={cn(
        'min-w-0 overflow-hidden rounded-lg border',
        props.className
      )}
    >
      <header className='flex flex-wrap items-center justify-between gap-x-4 gap-y-2.5 border-b px-4 py-3 sm:px-5'>
        <div className='min-w-0'>
          <h2 className='text-base font-semibold break-words'>{props.title}</h2>
          {props.description != null && (
            <p className='text-muted-foreground mt-0.5 text-sm'>
              {props.description}
            </p>
          )}
        </div>
        {props.action}
      </header>
      {props.children != null && (
        <div className={cn('p-4 sm:p-5', props.contentClassName)}>
          {props.children}
        </div>
      )}
    </section>
  )
}
