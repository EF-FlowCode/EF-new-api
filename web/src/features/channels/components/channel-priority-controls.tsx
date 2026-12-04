import { useContext, useState, useSyncExternalStore } from 'react'
import { GripVertical, Undo2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { formatNumber } from '@/lib/format'
import { Button } from '@/components/ui/button'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { CHANNEL_PRIORITY_GUIDE_KEY } from '../constants'
import type { ChannelPriorityOrderState } from '../hooks/use-channel-priority-order'
import {
  ChannelPriorityContext,
  type ChannelPriorityDragReason,
} from './channel-priority-context'
import { ChannelPriorityGuide } from './channel-priority-guide'

function useDragReasonHint(reason: ChannelPriorityDragReason) {
  const { t } = useTranslation()
  if (reason === 'sort') return t('Sort by priority to drag channels')
  if (reason === 'tag') return t('Disable tag grouping to drag channels')
  if (reason === 'busy') return t('Saving...')
  return null
}

export function ChannelPriorityHandle(props: { id: number }) {
  const controls = useContext(ChannelPriorityContext)
  const { t } = useTranslation()
  const reasonHint = useDragReasonHint(controls?.reason ?? null)
  if (!controls) return null
  const hint =
    reasonHint ??
    t('Drag to change priority. Use arrow keys to move, Escape to cancel.')
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <span className='inline-flex shrink-0'>
          <Button
            type='button'
            variant='ghost'
            size='icon-sm'
            className='text-muted-foreground cursor-grab touch-none active:cursor-grabbing'
            disabled={!!controls.reason}
            aria-label={t('Reorder channel {{id}}', { id: props.id })}
            onPointerDown={(event) => controls.start(event, props.id)}
            onKeyDown={(event) => controls.keyDown(event, props.id)}
          >
            <GripVertical className='size-4' aria-hidden />
          </Button>
        </span>
      </TooltipTrigger>
      <TooltipContent>{hint}</TooltipContent>
    </Tooltip>
  )
}

export function ChannelPriorityModeToggle(props: {
  active: boolean
  reason: ChannelPriorityDragReason
  onChange: () => void
}) {
  const { t } = useTranslation()
  const [guideOpen, setGuideOpen] = useState(false)
  const [guideSeen, setGuideSeen] = useState(() => {
    try {
      return localStorage.getItem(CHANNEL_PRIORITY_GUIDE_KEY) === 'seen'
    } catch {
      return false
    }
  })
  const handleGuideOpenChange = (open: boolean) => {
    setGuideOpen(open)
    if (open) return
    setGuideSeen(true)
    try {
      localStorage.setItem(CHANNEL_PRIORITY_GUIDE_KEY, 'seen')
    } catch {
      // Remember dismissal for this visit when browser storage is unavailable.
    }
  }
  // The finish button stays usable while saving so the mode can always be left.
  const reason = props.active && props.reason === 'busy' ? null : props.reason
  const hint = useDragReasonHint(reason) ?? t('Drag mode')
  return (
    <div className='flex shrink-0 items-center gap-1'>
      <Tooltip>
        <TooltipTrigger asChild>
          <span className='inline-flex'>
            <Button
              type='button'
              variant='outline'
              size='sm'
              className='text-muted-foreground aria-pressed:border-primary/30 aria-pressed:bg-primary/10 aria-pressed:text-primary aria-pressed:hover:bg-primary/15'
              aria-pressed={props.active}
              disabled={!!reason}
              onClick={() => {
                props.onChange()
                if (!props.active && !guideSeen) setGuideOpen(true)
              }}
            >
              <GripVertical className='size-4' aria-hidden />
              <span className='max-sm:hidden'>
                {props.active ? t('Finish reordering') : t('Drag mode')}
              </span>
            </Button>
          </span>
        </TooltipTrigger>
        <TooltipContent>{hint}</TooltipContent>
      </Tooltip>
      <ChannelPriorityGuide
        open={guideOpen}
        onOpenChange={handleGuideOpenChange}
      />
    </div>
  )
}

export function ChannelPriorityStatus(props: {
  order: ChannelPriorityOrderState
}) {
  const { t } = useTranslation()
  const order = props.order
  const hover = useSyncExternalStore(
    order.previewStore.subscribe,
    order.previewStore.getSnapshot
  )
  let message = ''
  if (order.saving) message = t('Saving...')
  else if (hover.preparing) message = t('Calculating priority...')
  else if (hover.preview && hover.drop) {
    const value =
      hover.preview.items.find((item) => item.id === hover.drop?.id)
        ?.priority ?? 0
    const visible = new Set(order.items.map((item) => item.id))
    const hidden = hover.preview.changes.filter(
      (item) => !visible.has(item.id)
    ).length
    message = t('New priority: {{priority}} · {{count}} channels affected', {
      priority: formatNumber(value),
      count: hover.preview.changes.length,
    })
    if (hidden) {
      message += ` · ${t('{{count}} outside this view', { count: hidden })}`
    }
    if (hover.drop.position === 'same') {
      message += ` · ${t('Join the same priority tier')}`
    } else {
      message += ` · ${t('Release to insert a new priority tier')}`
    }
  } else if (order.active) {
    message = t(
      'Drop between tiers to change priority, or in the center to join a tier'
    )
  }
  if (!message && !order.undo?.changes.length) return null
  return (
    <div className='text-muted-foreground flex shrink-0 flex-wrap items-center justify-between gap-2 px-1 text-xs'>
      <span role='status' aria-live='polite'>
        {message || t('Channel priorities saved')}
      </span>
      {!!order.undo?.changes.length && (
        <Button
          type='button'
          variant='ghost'
          size='sm'
          disabled={order.active || order.saving}
          onClick={() => void order.restore()}
        >
          <Undo2 className='size-3.5' aria-hidden />
          {t('Undo')}
        </Button>
      )}
    </div>
  )
}
