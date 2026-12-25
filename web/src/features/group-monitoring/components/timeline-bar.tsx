import { useRef, useState, type KeyboardEvent } from 'react'
import { cn } from '@/lib/utils'
import { Popover, PopoverAnchor, PopoverContent } from '@/components/ui/popover'
import { performanceColor } from '../lib/model-performance'

type TimelineBarProps = {
  /** 从旧到新；空值表示这一段没有样本 */
  rates: ReadonlyArray<number | null | undefined>
  /** 某一段的说明：标题是时间，下面每行一个指标 */
  describe: (index: number) => { title: string; lines: string[] }
  'aria-label': string
  className?: string
}

/**
 * eflow: 分组和模型共用的状态时间线。整条只有一个焦点和一个说明浮层：
 * 鼠标移动、触屏点按、键盘左右键都能查看每一段。
 */
export function TimelineBar(props: TimelineBarProps) {
  const { rates, describe } = props
  const barRef = useRef<HTMLDivElement>(null)
  const [active, setActive] = useState<number | null>(null)
  const last = rates.length - 1
  if (last < 0) return <span className='text-muted-foreground'>—</span>

  const indexAt = (clientX: number) => {
    const rect = barRef.current?.getBoundingClientRect()
    if (!rect?.width) return last
    const index = Math.floor(((clientX - rect.left) / rect.width) * (last + 1))
    return Math.min(last, Math.max(0, index))
  }

  const onKeyDown = (event: KeyboardEvent) => {
    const from = active ?? last + 1
    const target = {
      ArrowLeft: from - 1,
      ArrowRight: from + 1,
      Home: 0,
      End: last,
    }[event.key]
    if (target === undefined) return
    event.preventDefault()
    setActive(Math.min(last, Math.max(0, target)))
  }

  const shown = Math.min(active ?? last, last)
  const detail = describe(shown)

  return (
    <Popover
      open={active != null}
      onOpenChange={(open) => {
        if (!open) setActive(null)
      }}
    >
      <div
        ref={barRef}
        role='slider'
        tabIndex={0}
        aria-label={props['aria-label']}
        aria-valuemin={1}
        aria-valuemax={last + 1}
        aria-valuenow={shown + 1}
        aria-valuetext={[detail.title, ...detail.lines].join(' · ')}
        className={cn(
          'focus-visible:ring-ring relative flex h-5 w-full gap-px rounded-sm outline-none focus-visible:ring-2 focus-visible:ring-offset-2',
          props.className
        )}
        onPointerMove={(event) => {
          if (event.pointerType === 'mouse') setActive(indexAt(event.clientX))
        }}
        onPointerLeave={(event) => {
          if (event.pointerType === 'mouse') setActive(null)
        }}
        onClick={(event) => setActive(indexAt(event.clientX))}
        onKeyDown={onKeyDown}
        onBlur={() => setActive(null)}
      >
        {rates.map((rate, index) => (
          <span
            key={index}
            className={cn(
              'min-w-0 flex-1 rounded-[1px]',
              index === active && 'opacity-70'
            )}
            style={{ background: performanceColor(rate) }}
          />
        ))}
        <PopoverAnchor asChild>
          <span
            aria-hidden='true'
            className='pointer-events-none absolute inset-y-0 w-px'
            style={{ left: `${((shown + 0.5) / (last + 1)) * 100}%` }}
          />
        </PopoverAnchor>
      </div>
      <PopoverContent
        side='top'
        updatePositionStrategy='always'
        className='pointer-events-none w-auto max-w-72 px-3 py-2 text-xs tabular-nums'
        onOpenAutoFocus={(event) => event.preventDefault()}
        onCloseAutoFocus={(event) => event.preventDefault()}
        onInteractOutside={(event) => {
          if (barRef.current?.contains(event.target as Node)) {
            event.preventDefault()
          }
        }}
      >
        <div className='font-medium'>{detail.title}</div>
        {detail.lines.map((line) => (
          <div key={line}>{line}</div>
        ))}
      </PopoverContent>
    </Popover>
  )
}
