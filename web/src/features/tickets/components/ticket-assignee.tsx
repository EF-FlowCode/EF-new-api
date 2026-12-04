import { useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { UserCog, UserPlus } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { useAuthStore } from '@/stores/auth-store'
import { getRequestErrorMessage } from '@/lib/api'
import { getRoleLabelKey } from '@/lib/roles'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { assignTicket } from '../api'
import type { TicketStaffState } from '../hooks/use-ticket-staff'
import {
  getAssigneeName,
  getStaffDisplayName,
  getTicketAssigneeId,
  getTicketAssignPermissions,
  hasTicketAssignAction,
} from '../lib/ticket-assignment'
import { TICKET_LIST_QUERY_KEY } from '../lib/ticket-list-view'
import type { Ticket, TicketStaffUser } from '../types'

type TicketAssigneeNameProps = {
  ticket: Ticket
  staffById: ReadonlyMap<number, TicketStaffUser>
  className?: string
}

/** 工单当前负责人的名字；未指派时显示「未指派」 */
export function TicketAssigneeName(props: TicketAssigneeNameProps) {
  const { ticket, staffById, className } = props
  const { t } = useTranslation()
  const name = getAssigneeName(getTicketAssigneeId(ticket), staffById)

  if (!name) {
    return (
      <span className={cn('text-muted-foreground', className)}>
        {t('Unassigned')}
      </span>
    )
  }
  return (
    <span className={cn('truncate', className)} title={name}>
      {name}
    </span>
  )
}

/** 当前登录用户对这张工单能做哪些指派操作 */
function useTicketAssignPermissions(ticket: Ticket) {
  const role = useAuthStore((state) => state.auth.user?.role)
  const currentUserId = useAuthStore((state) => state.auth.user?.id)
  const assigneeId = getTicketAssigneeId(ticket)
  return {
    currentUserId,
    assigneeId,
    permissions: getTicketAssignPermissions({
      role,
      currentUserId,
      assigneeId,
    }),
  }
}

type TicketAssigneeCellProps = {
  ticket: Ticket
  staff: TicketStaffState
  className?: string
}

/**
 * 列表里的「指派给」：负责人名字 + 快捷操作，桌面表格和移动端卡片共用。
 * 有可做的操作时整格拦住点击（和勾选框那一格一样），点偏了不会进详情；
 * 没有操作时不拦，点名字照常进详情。
 */
export function TicketAssigneeCell(props: TicketAssigneeCellProps) {
  const { ticket, staff, className } = props
  const { permissions } = useTicketAssignPermissions(ticket)
  const hasAction = hasTicketAssignAction(permissions)

  return (
    <div
      className={cn(
        'flex min-w-0 items-center justify-between gap-2',
        hasAction && '-m-2 p-2',
        className
      )}
      onClick={hasAction ? (event) => event.stopPropagation() : undefined}
    >
      <TicketAssigneeName
        ticket={ticket}
        staffById={staff.staffById}
        className='min-w-0 text-xs'
      />
      <TicketAssignActions ticket={ticket} staff={staff} size='compact' />
    </div>
  )
}

type TicketAssignActionsProps = {
  ticket: Ticket
  staff: TicketStaffState
  /** compact：列表行里的小按钮；default：详情页顶部的常规按钮 */
  size?: 'compact' | 'default'
  /** 操作结束后刷新所在页面（详情页用来重新加载当前工单）；工单列表的缓存这里统一失效 */
  onChanged?: () => void | Promise<void>
}

/**
 * 工单的指派操作：「认领」（未指派时，所有客服及以上可用）和「指派 / 转派」下拉
 * （仅管理员及以上，含「取消指派」）。没有可做的操作时不渲染。
 * 根节点拦住点击冒泡：放在可整行点击的列表里时，点按钮和菜单项不会顺带进详情。
 */
export function TicketAssignActions(props: TicketAssignActionsProps) {
  const { ticket, staff, size = 'default', onChanged } = props
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const { currentUserId, assigneeId, permissions } =
    useTicketAssignPermissions(ticket)
  const [pending, setPending] = useState(false)

  if (!hasTicketAssignAction(permissions)) return null

  const compact = size === 'compact'
  const buttonClass = compact ? 'h-7 px-2 text-xs' : undefined
  const assignLabel = assigneeId === 0 ? t('Assign') : t('Reassign')

  const assign = async (nextAssigneeId: number, successMessage: string) => {
    if (pending || nextAssigneeId === assigneeId) return
    setPending(true)
    try {
      await assignTicket(ticket.id, nextAssigneeId, assigneeId)
      toast.success(successMessage)
    } catch (error) {
      toast.error(getRequestErrorMessage(error, t('Failed to assign ticket')))
    }
    // 成功后要刷新；失败多半是别人刚改过负责人，也刷新一次让页面跟上最新状态
    try {
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: TICKET_LIST_QUERY_KEY }),
        onChanged?.(),
      ])
    } finally {
      setPending(false)
    }
  }

  return (
    <div
      className='flex shrink-0 items-center gap-1.5'
      onClick={(event) => event.stopPropagation()}
    >
      {permissions.canClaim && (
        <Button
          variant='outline'
          size='sm'
          className={buttonClass}
          disabled={pending}
          onClick={() => void assign(currentUserId ?? 0, t('Ticket claimed'))}
        >
          <UserPlus className='size-3.5' />
          {t('Claim')}
        </Button>
      )}
      {permissions.canAssign && (
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            {/* 列表行里只放图标省宽度，文字留给读屏和悬停提示 */}
            <Button
              variant='outline'
              size='sm'
              className={compact ? 'size-7 p-0' : undefined}
              disabled={pending}
              title={compact ? assignLabel : undefined}
            >
              <UserCog className='size-3.5' />
              <span className={compact ? 'sr-only' : undefined}>
                {assignLabel}
              </span>
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align='end' className='max-h-80 w-60'>
            <DropdownMenuLabel>{assignLabel}</DropdownMenuLabel>
            <DropdownMenuSeparator />
            {staff.isLoading ? (
              <div className='text-muted-foreground px-2 py-1.5 text-sm'>
                {t('Loading...')}
              </div>
            ) : staff.isError ? (
              <div className='text-muted-foreground px-2 py-1.5 text-sm'>
                {t('Failed to load support staff')}
              </div>
            ) : staff.staff.length === 0 ? (
              <div className='text-muted-foreground px-2 py-1.5 text-sm'>
                {t('No support staff available')}
              </div>
            ) : (
              <DropdownMenuRadioGroup
                value={String(assigneeId)}
                onValueChange={(value) => {
                  const target = staff.staffById.get(Number(value))
                  if (!target) return
                  void assign(
                    target.id,
                    t('Ticket assigned to {{name}}', {
                      name: getStaffDisplayName(target),
                    })
                  )
                }}
              >
                {staff.staff.map((user) => (
                  <DropdownMenuRadioItem key={user.id} value={String(user.id)}>
                    <span className='min-w-0 flex-1 truncate'>
                      {getStaffDisplayName(user)}
                    </span>
                    <span className='text-muted-foreground shrink-0 text-xs'>
                      {t(getRoleLabelKey(user.role))}
                    </span>
                  </DropdownMenuRadioItem>
                ))}
              </DropdownMenuRadioGroup>
            )}
            {permissions.canUnassign && (
              <>
                <DropdownMenuSeparator />
                <DropdownMenuItem
                  onSelect={() =>
                    void assign(0, t('Ticket returned to the unclaimed pool'))
                  }
                >
                  {t('Unassign')}
                </DropdownMenuItem>
              </>
            )}
          </DropdownMenuContent>
        </DropdownMenu>
      )}
    </div>
  )
}
