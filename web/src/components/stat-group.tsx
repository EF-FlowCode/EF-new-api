import { useState, type ReactNode } from 'react'
import type { LucideIcon } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import type { StatValue } from '@/lib/stat-value'
import { cn } from '@/lib/utils'
import { Popover, PopoverAnchor, PopoverContent } from '@/components/ui/popover'
import { Skeleton } from '@/components/ui/skeleton'
import { InlineError } from '@/components/inline-error'

export type StatItem = {
  key: string
  label: ReactNode
  /** 用 numberStat() / quotaStat() 生成；其它短文本直接传 { text } */
  value: StatValue
  icon?: LucideIcon
  /** 标题没说清的补充信息；不要重复标题 */
  hint?: ReactNode
  valueClassName?: string
}

type StatGroupProps = {
  /** 主指标，2–4 个 */
  items: StatItem[]
  /** 次要指标，在主指标下方小字排成一行 */
  secondary?: StatItem[]
  loading?: boolean
  /** 加载失败：整组换成错误提示，不显示 0 */
  error?: boolean
  errorMessage?: string
  onRetry?: () => void
  retrying?: boolean
  className?: string
  'aria-label'?: string
}

/**
 * eflow: 全站唯一的统计卡。
 * 列数由可用宽度决定（auto-fit），侧栏展开、窄屏都不会挤压；大数字缩写，悬停或点按看完整值。
 */
export function StatGroup(props: StatGroupProps) {
  const { items, secondary = [], loading = false } = props

  if (props.error) {
    return (
      <div className={cn('rounded-lg border p-4 sm:p-5', props.className)}>
        <InlineError
          message={props.errorMessage}
          onRetry={props.onRetry}
          retrying={props.retrying}
        />
      </div>
    )
  }

  return (
    <div
      className={cn('overflow-hidden rounded-lg border', props.className)}
      role='group'
      aria-label={props['aria-label']}
      aria-busy={loading}
    >
      {/* 每格画左、上边框并整体外移 1px，由外层裁掉最外圈：换行后分隔线仍然完整，
          最后一行不满时由剩下的格子撑满 */}
      <dl className='-ms-px -mt-px flex flex-wrap'>
        {items.map((item) => {
          const Icon = item.icon
          return (
            <div
              key={item.key}
              className='flex min-w-0 flex-[1_1_9.5rem] flex-col gap-1.5 border-s border-t px-4 py-3.5 sm:flex-[1_1_12rem] sm:px-5 sm:py-4'
            >
              <dt className='text-muted-foreground flex items-center gap-2 text-sm'>
                {Icon && (
                  <Icon className='size-4 shrink-0' aria-hidden='true' />
                )}
                <span className='min-w-0'>{item.label}</span>
              </dt>
              <dd
                className={cn(
                  'text-foreground text-xl font-semibold tracking-tight tabular-nums sm:text-2xl',
                  item.valueClassName
                )}
              >
                {loading ? (
                  <Skeleton className='h-7 w-24 sm:h-8' />
                ) : (
                  <StatText value={item.value} />
                )}
              </dd>
              {item.hint != null && (
                <dd className='text-muted-foreground text-xs leading-5 break-words'>
                  {item.hint}
                </dd>
              )}
            </div>
          )
        })}
      </dl>
      {secondary.length > 0 && (
        <dl className='bg-muted/30 flex flex-wrap gap-x-6 gap-y-2 border-t px-4 py-2.5 text-sm sm:px-5'>
          {secondary.map((item) => (
            <div key={item.key} className='flex items-baseline gap-2'>
              <dt className='text-muted-foreground'>{item.label}</dt>
              <dd
                className={cn('font-medium tabular-nums', item.valueClassName)}
              >
                {loading ? (
                  <Skeleton className='inline-block h-4 w-12 align-middle' />
                ) : (
                  <StatText value={item.value} />
                )}
              </dd>
            </div>
          ))}
        </dl>
      )}
    </div>
  )
}

/** 缩写过的数字：鼠标悬停、触屏点按、键盘回车都能看到完整值 */
export function StatText({ value }: { value: StatValue }) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)

  if (!value.full) {
    return <span className='whitespace-nowrap'>{value.text}</span>
  }

  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverAnchor asChild>
        <button
          type='button'
          className='focus-visible:ring-ring decoration-muted-foreground/50 cursor-help rounded-sm whitespace-nowrap underline decoration-dotted decoration-1 underline-offset-4 outline-none focus-visible:ring-2'
          aria-label={t('{{value}}, full value {{full}}', {
            value: value.text,
            full: value.full,
          })}
          onPointerEnter={(event) => {
            if (event.pointerType === 'mouse') setOpen(true)
          }}
          onPointerLeave={(event) => {
            if (event.pointerType === 'mouse') setOpen(false)
          }}
          onClick={() => setOpen(true)}
        >
          {value.text}
        </button>
      </PopoverAnchor>
      <PopoverContent
        side='top'
        className='w-auto px-3 py-1.5 text-sm tabular-nums'
        onOpenAutoFocus={(event) => event.preventDefault()}
        onCloseAutoFocus={(event) => event.preventDefault()}
      >
        {value.full}
      </PopoverContent>
    </Popover>
  )
}
