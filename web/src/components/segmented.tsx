import type { LucideIcon } from 'lucide-react'
import { cn } from '@/lib/utils'

export type SegmentedOption<T extends string> = {
  value: T
  label: string
  icon?: LucideIcon
}

type SegmentedProps<T extends string> = {
  /** null 表示当前没有选中任何一项（例如用了自定义时间范围） */
  value: T | null
  options: readonly SegmentedOption<T>[]
  onChange: (value: T) => void
  'aria-label': string
  className?: string
}

/**
 * eflow: 分段切换（图表指标、时间范围、状态）。全站统一这一种，不再各页手写。
 * 放不下时自身横向滚动，不撑宽页面。
 */
export function Segmented<T extends string>(props: SegmentedProps<T>) {
  return (
    <div
      role='group'
      aria-label={props['aria-label']}
      className={cn(
        'bg-muted/60 inline-flex h-9 max-w-full items-stretch overflow-x-auto rounded-md border p-0.5 sm:h-8',
        props.className
      )}
    >
      {props.options.map((option) => {
        const Icon = option.icon
        const active = props.value === option.value
        return (
          <button
            key={option.value}
            type='button'
            aria-pressed={active}
            onClick={() => props.onChange(option.value)}
            className={cn(
              'focus-visible:ring-ring inline-flex shrink-0 items-center gap-1.5 rounded-[5px] px-3 text-xs font-medium whitespace-nowrap transition-colors outline-none focus-visible:ring-2',
              active
                ? 'bg-background text-foreground shadow-sm'
                : 'text-muted-foreground hover:text-foreground'
            )}
          >
            {Icon && <Icon className='size-3.5' aria-hidden='true' />}
            {option.label}
          </button>
        )
      })}
    </div>
  )
}
