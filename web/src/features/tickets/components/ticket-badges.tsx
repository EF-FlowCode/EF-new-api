import { useTranslation } from 'react-i18next'
import { cn } from '@/lib/utils'
import { Badge } from '@/components/ui/badge'
import {
  TICKET_PRIORITY_META,
  TICKET_STATUS_META,
  TICKET_TYPE_LABELS,
} from '../lib/ticket-utils'
import type { Ticket, TicketPriority, TicketStatus } from '../types'

/** 工单列表（桌面表格与移动端卡片）共用的类型 / 状态 / 优先级徽标 */

export function TicketTypeBadge({ ticket }: { ticket: Ticket }) {
  const { t } = useTranslation()
  return (
    <Badge variant='outline' className='font-normal'>
      {t(TICKET_TYPE_LABELS[ticket.type] || ticket.type)}
    </Badge>
  )
}

/** 状态不在已知范围内时不渲染 */
export function TicketStatusBadge({ ticket }: { ticket: Ticket }) {
  const { t } = useTranslation()
  const meta = TICKET_STATUS_META[ticket.status as TicketStatus] ?? null
  if (!meta) return null
  return (
    <Badge variant='outline' className={cn('font-normal', meta.badgeClass)}>
      {t(meta.labelKey)}
    </Badge>
  )
}

export function TicketPriorityBadge({ ticket }: { ticket: Ticket }) {
  const { t } = useTranslation()
  const meta =
    TICKET_PRIORITY_META[ticket.priority as TicketPriority] ??
    TICKET_PRIORITY_META[2]
  return (
    <Badge variant='outline' className={cn('font-normal', meta.className)}>
      {t(meta.labelKey)}
    </Badge>
  )
}
