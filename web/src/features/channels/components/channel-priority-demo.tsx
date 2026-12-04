import { useEffect, useRef, useState } from 'react'
import { GripVertical, MousePointer2 } from 'lucide-react'
import { motion } from 'motion/react'
import { useTranslation } from 'react-i18next'
import { formatNumber } from '@/lib/format'
import { cn } from '@/lib/utils'
import { useMediaQuery } from '@/hooks/use-media-query'
import { Badge } from '@/components/ui/badge'

const frames = [
  { at: 0, phase: 'ready', lifted: false },
  { at: 700, phase: 'lift', lifted: true },
  { at: 1500, phase: 'target', lifted: true },
  { at: 3000, phase: 'done', lifted: false },
] as const

/** Animated table-view walkthrough of a priority drag (ported from upstream 5c31c1fa9). */
export function ChannelPriorityDemo(props: {
  mode: 'same' | 'insert'
  playing: boolean
  onComplete: () => void
}) {
  const { t } = useTranslation()
  const reduced = useMediaQuery('(prefers-reduced-motion: reduce)')
  const [frame, setFrame] = useState(0)
  const elapsed = useRef(0)
  const current = frames[reduced ? frames.length - 1 : frame]
  const same = props.mode === 'same'
  const reached = current.phase === 'target' || current.phase === 'done'
  const between = !same && reached
  const result = same ? 80 : 90
  const reorder = between && current.phase === 'done'
  const order = reorder ? ['A', 'C', 'B'] : ['A', 'B', 'C']
  let pointerY = 150
  if (reached) pointerY = same ? 92 : 66
  let instruction = t('Drag the handle to move a channel.')
  if (current.phase === 'target') {
    instruction = same
      ? t('Release to join priority {{priority}}', {
          priority: formatNumber(result),
        })
      : t('Release to insert a new priority tier')
  } else if (current.phase === 'done') {
    instruction = t('New priority: {{priority}}', {
      priority: formatNumber(result),
    })
  }

  useEffect(() => {
    if (reduced || !props.playing) return
    const started = performance.now()
    const timers = frames
      .map((item, index) => ({ ...item, index }))
      .filter((item) => item.at > elapsed.current)
      .map((item) =>
        window.setTimeout(() => setFrame(item.index), item.at - elapsed.current)
      )
    // Keep the completed result visible before starting the next named demo.
    timers.push(window.setTimeout(props.onComplete, 5200 - elapsed.current))
    return () => {
      elapsed.current += performance.now() - started
      timers.forEach(window.clearTimeout)
    }
  }, [props.playing, props.onComplete, reduced])

  return (
    <div>
      <div
        className={cn(
          'mb-3 grid gap-1.5 rounded-lg border p-3',
          same
            ? 'border-primary/30 bg-primary/5'
            : 'border-amber-500/40 bg-amber-500/5'
        )}
      >
        <p className='text-sm font-medium'>
          {same
            ? t('Drop in the center to use the same priority.')
            : t('Drop at an edge to create a different priority.')}
        </p>
        <p className='text-muted-foreground text-xs tabular-nums'>
          {t('Priority')} {formatNumber(0)} → {formatNumber(result)}
        </p>
      </div>
      <ol
        aria-label={t('Table view')}
        className='bg-muted/30 relative m-0 h-52 list-none overflow-hidden rounded-xl border p-0'
      >
        {current.lifted && (
          <>
            <li
              aria-hidden
              role='presentation'
              className='absolute inset-x-3 top-35 h-13 rounded-lg border border-dashed opacity-30'
            />
            <motion.li
              aria-hidden
              role='presentation'
              animate={{ y: pointerY }}
              transition={{ duration: reduced ? 0 : 0.6 }}
              className='absolute top-3 left-6 z-30'
            >
              <MousePointer2 className='fill-primary text-primary-foreground size-5 drop-shadow' />
            </motion.li>
          </>
        )}
        {between && (
          <li
            aria-hidden
            role='presentation'
            className='absolute inset-x-3 top-[4.5rem] z-20 h-0.5 rounded-full bg-amber-500'
          />
        )}
        {order.map((name, index) => {
          const lifted = name === 'C' && current.lifted
          const peer = same && reached && name !== 'A'
          const target = name === 'B' && current.phase !== 'done'
          let priority = name === 'A' ? 100 : 80
          if (name === 'C') priority = reached ? result : 0
          let y = index * 64
          if (lifted) y = reached ? 20 : 96
          return (
            <motion.li
              key={name}
              initial={false}
              animate={{ y, x: lifted ? 6 : 0, scale: lifted ? 1.015 : 1 }}
              transition={{
                duration: reduced ? 0 : 0.6,
                ease: [0.22, 1, 0.36, 1],
              }}
              className={cn(
                'bg-background absolute top-3 left-3 flex min-w-0 rounded-lg border',
                lifted
                  ? 'right-6 left-auto h-9 w-[60%] items-center gap-2 px-2'
                  : 'right-3 h-13 items-center gap-2 px-3',
                peer && 'border-primary bg-primary/5',
                target && same && 'border-primary',
                target && !same && 'border-amber-500',
                lifted && 'bg-background z-10 shadow-lg',
                lifted && same && 'border-primary',
                name === 'C' &&
                  !same &&
                  (lifted || reached) &&
                  'border-amber-500'
              )}
            >
              {target && (
                <span
                  aria-hidden
                  className={cn(
                    'pointer-events-none absolute',
                    same
                      ? 'border-primary/60 bg-primary/10 inset-x-0 inset-y-2 border-y border-dashed'
                      : 'inset-x-0 top-0 h-2 border-b border-dashed border-amber-500/60 bg-amber-500/10'
                  )}
                />
              )}
              <div className='relative flex min-w-0 items-center gap-2'>
                <span
                  className='text-muted-foreground relative shrink-0'
                  aria-hidden
                >
                  <GripVertical
                    className={cn('size-4', lifted && 'text-primary')}
                  />
                </span>
                <span className='min-w-0 truncate text-sm font-medium'>
                  {t('Channel {{name}}', { name })}
                </span>
              </div>
              <Badge
                variant='outline'
                className={cn(
                  'relative ml-auto shrink-0 tabular-nums',
                  peer && 'border-primary/30 text-primary'
                )}
              >
                {t('Priority')} {formatNumber(priority)}
              </Badge>
            </motion.li>
          )
        })}
      </ol>
      <p
        role='status'
        className='text-muted-foreground mt-3 min-h-5 text-sm leading-5'
      >
        {instruction}
      </p>
    </div>
  )
}
