import { createContext, type KeyboardEvent, type PointerEvent } from 'react'

/** Why drag ordering is unavailable right now; null means it is available. */
export type ChannelPriorityDragReason = 'sort' | 'tag' | 'busy' | null

type PriorityControls = {
  reason: ChannelPriorityDragReason
  start: (event: PointerEvent<HTMLButtonElement>, id: number) => void
  keyDown: (event: KeyboardEvent<HTMLButtonElement>, id: number) => void
}

export const ChannelPriorityContext = createContext<PriorityControls | null>(
  null
)
