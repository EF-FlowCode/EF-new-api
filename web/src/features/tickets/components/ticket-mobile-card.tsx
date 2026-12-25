import { type Row } from '@tanstack/react-table'
import { useTranslation } from 'react-i18next'
import { formatTimestampToDate } from '@/lib/format'
import { Checkbox } from '@/components/ui/checkbox'
import type { TicketStaffState } from '../hooks/use-ticket-staff'
import type { Ticket } from '../types'
import { TicketAssigneeCell } from './ticket-assignee'
import {
  TicketPriorityBadge,
  TicketStatusBadge,
  TicketTypeBadge,
} from './ticket-badges'

type TicketMobileCardProps = {
  row: Row<Ticket>
  /** 管理 / 客服侧：卡片左侧带勾选框，手机上也能批量操作 */
  selectable: boolean
  /** 管理 / 客服侧：显示工单所属用户 */
  showUser: boolean
  /** 管理 / 客服侧传入负责人列表，显示「指派给」一行（含认领 / 指派快捷操作）；用户侧不传 */
  staff?: TicketStaffState
}

/**
 * 移动端的工单卡片：主题 + 编号一行，类型 / 状态 / 优先级 / 更新时间一行，
 * 管理端再加所属用户和「指派给」各一行
 */
export function TicketMobileCard(props: TicketMobileCardProps) {
  const { row, selectable, showUser, staff } = props
  const { t } = useTranslation()
  const ticket = row.original

  return (
    <div className='flex items-start gap-3'>
      {selectable && (
        <div className='-m-1 p-1' onClick={(event) => event.stopPropagation()}>
          <Checkbox
            aria-label={t('Select ticket')}
            checked={row.getIsSelected()}
            onCheckedChange={(value) => row.toggleSelected(value === true)}
          />
        </div>
      )}
      <div className='min-w-0 flex-1 space-y-2'>
        <div className='flex items-start justify-between gap-3'>
          <span className='line-clamp-2 min-w-0 text-sm font-medium wrap-anywhere'>
            {ticket.subject}
          </span>
          <span className='text-muted-foreground shrink-0 font-mono text-xs'>
            #{ticket.id}
          </span>
        </div>
        <div className='flex flex-wrap items-center gap-1.5'>
          <TicketTypeBadge ticket={ticket} />
          <TicketStatusBadge ticket={ticket} />
          <TicketPriorityBadge ticket={ticket} />
          <span className='text-muted-foreground ml-auto text-xs'>
            {formatTimestampToDate(ticket.updated_time)}
          </span>
        </div>
        {showUser && (
          <div className='text-muted-foreground font-mono text-xs'>
            {ticket.username || `#${ticket.user_id}`}
          </div>
        )}
        {staff && (
          <div className='flex items-center gap-2 text-xs'>
            <span className='text-muted-foreground shrink-0'>
              {t('Assigned to')}
            </span>
            <TicketAssigneeCell
              ticket={ticket}
              staff={staff}
              className='flex-1'
            />
          </div>
        )}
      </div>
    </div>
  )
}
