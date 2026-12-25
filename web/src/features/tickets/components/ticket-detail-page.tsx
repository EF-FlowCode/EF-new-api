import { useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { ArrowLeft, RefreshCw } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { useAuthStore } from '@/stores/auth-store'
import { getRequestErrorMessage } from '@/lib/api'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Skeleton } from '@/components/ui/skeleton'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { ErrorState } from '@/components/error-state'
import { InlineError } from '@/components/inline-error'
import { SectionPageLayout } from '@/components/layout'
import {
  adminUpdateTicketStatus,
  closeTicket,
  fetchTicketDetail,
  postTicketReply,
} from '../api'
import { useTicketStaff } from '../hooks/use-ticket-staff'
import { TICKET_LIST_QUERY_KEY } from '../lib/ticket-list-view'
import {
  TICKET_STATUS_META,
  canCloseTicket,
  canReplyTicket,
  formatTicketTimestamp,
} from '../lib/ticket-utils'
import { REFUND_STATUS, TICKET_STATUS, type TicketStatus } from '../types'
import { InvoiceDetailCard } from './invoice-detail-card'
import { RefundDetailCard } from './refund-detail-card'
import { TicketAssignActions, TicketAssigneeName } from './ticket-assignee'
import {
  TicketPriorityBadge,
  TicketStatusBadge,
  TicketTypeBadge,
} from './ticket-badges'
import { TicketConversation } from './ticket-conversation'
import { TicketReplyBox } from './ticket-reply-box'
import { TicketUserProfileSheet } from './user-profile-sheet'

type Props = {
  ticketId: number
  /** 管理端嵌在 AdminPage 里（标题由骨架显示对象名），工单标题放在内容区 */
  admin: boolean
  /** 返回工单列表 */
  onBack: () => void
}

export function TicketDetailPage({ ticketId, admin, onBack }: Props) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const currentUserId = useAuthStore((state) => state.auth.user?.id ?? 0)
  const [closeOpen, setCloseOpen] = useState(false)
  const [closing, setClosing] = useState(false)
  // 负责人列表：管理端用来显示「指派给」和指派下拉；用户端不请求
  const staff = useTicketStaff(admin)

  const query = useQuery({
    queryKey: ['tickets', 'detail', admin, ticketId],
    queryFn: ({ signal }) => fetchTicketDetail(ticketId, admin, signal),
    retry: false,
    meta: { handlesServerError: true },
  })
  const detail = query.data
  const ticket = detail?.ticket

  /** 写操作后刷新当前工单，并让列表下次显示时重新取数 */
  const reload = async () => {
    await Promise.all([
      query.refetch(),
      queryClient.invalidateQueries({ queryKey: TICKET_LIST_QUERY_KEY }),
    ])
  }

  const handleReply = async (content: string, attachmentIds: number[]) => {
    try {
      await postTicketReply(ticketId, content, admin, attachmentIds)
    } catch (e) {
      toast.error(getRequestErrorMessage(e, t('Failed to send reply')))
      return false
    }
    toast.success(t('Reply sent'))
    await reload()
    return true
  }

  const handleClose = async () => {
    setClosing(true)
    try {
      await closeTicket(ticketId, admin)
      toast.success(t('Ticket closed'))
      setCloseOpen(false)
      await reload()
    } catch (e) {
      toast.error(getRequestErrorMessage(e, t('Failed to close ticket')))
    } finally {
      setClosing(false)
    }
  }

  const handleStatusChange = async (next: TicketStatus) => {
    try {
      await adminUpdateTicketStatus(ticketId, next)
      toast.success(t('Status updated'))
      await reload()
    } catch (e) {
      toast.error(getRequestErrorMessage(e, t('Failed to update status')))
    }
  }

  const title =
    ticket?.subject || (ticket ? '—' : `${t('Ticket')} #${ticketId}`)

  const summary = ticket ? (
    <span className='mt-1.5 flex flex-wrap items-center gap-x-3 gap-y-1.5'>
      <span className='flex flex-wrap items-center gap-1.5'>
        <TicketStatusBadge ticket={ticket} />
        <TicketTypeBadge ticket={ticket} />
        <TicketPriorityBadge ticket={ticket} />
      </span>
      <span className='tabular-nums'>#{ticket.id}</span>
      <span className='tabular-nums'>
        {t('Created')} {formatTicketTimestamp(ticket.created_time)}
      </span>
      <span className='tabular-nums'>
        {t('Updated')} {formatTicketTimestamp(ticket.updated_time)}
      </span>
      {admin && ticket.username && (
        <span>
          {t('User')} {ticket.username}
        </span>
      )}
      {admin && (
        <span>
          {t('Assigned to')}{' '}
          <TicketAssigneeName ticket={ticket} staffById={staff.staffById} />
        </span>
      )}
    </span>
  ) : null

  const actions = (
    <>
      <Button
        variant='outline'
        size='sm'
        disabled={query.isFetching}
        onClick={() => void query.refetch()}
      >
        <RefreshCw
          className={cn('size-3.5', query.isFetching && 'animate-spin')}
        />
        {t('Refresh')}
      </Button>
      {ticket && admin && (
        <>
          <TicketUserProfileSheet
            ticketId={ticket.id}
            username={ticket.username}
            userId={ticket.user_id}
          />
          <Select
            value={String(ticket.status)}
            onValueChange={(v) =>
              void handleStatusChange(Number(v) as TicketStatus)
            }
          >
            <SelectTrigger
              size='sm'
              className='min-w-28'
              aria-label={t('Status')}
            >
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {Object.values(TICKET_STATUS).map((s) => (
                <SelectItem key={s} value={String(s)}>
                  {t(TICKET_STATUS_META[s].labelKey)}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          {/* 认领（未指派时）与指派 / 转派（仅管理员）；没有可做的操作时不渲染 */}
          <TicketAssignActions
            ticket={ticket}
            staff={staff}
            onChanged={reload}
          />
        </>
      )}
      {ticket && canCloseTicket(ticket.status) && (
        <Button
          variant='outline'
          size='sm'
          className='text-destructive hover:text-destructive'
          onClick={() => setCloseOpen(true)}
        >
          {t('Close ticket')}
        </Button>
      )}
    </>
  )

  const hasDetails = Boolean(detail?.invoice || detail?.refund)

  let body = (
    <div className='space-y-4' aria-busy='true'>
      <Skeleton className='h-48 w-full' />
      <Skeleton className='h-40 w-full' />
    </div>
  )
  if (ticket && detail) {
    body = (
      <div
        className={cn(
          'grid items-start gap-4',
          hasDetails &&
            '@4xl/content:grid-cols-[minmax(0,1fr)_minmax(20rem,26rem)]'
        )}
      >
        <div className='min-w-0 space-y-4'>
          <TicketConversation
            key={ticketId}
            messages={detail.messages ?? []}
            currentUserId={admin ? undefined : currentUserId}
          />
          {canReplyTicket(ticket.status) ? (
            <TicketReplyBox onSubmit={handleReply} />
          ) : (
            <p className='bg-muted/40 text-muted-foreground rounded-lg border px-4 py-3 text-sm'>
              {admin
                ? t('This ticket is closed. Change its status to reopen it.')
                : t(
                    'This ticket is closed. Create a new ticket if you still need help.'
                  )}
            </p>
          )}
        </div>
        {hasDetails && (
          // 窄屏上用户先看对话；处理人先看要审批的内容
          <div
            className={cn(
              'min-w-0 space-y-4',
              admin && 'order-first @4xl/content:order-none'
            )}
          >
            {detail.invoice && (
              <InvoiceDetailCard
                ticket={ticket}
                invoice={detail.invoice}
                orders={detail.invoice_orders ?? []}
                admin={admin}
                onChanged={reload}
              />
            )}
            {detail.refund && (
              <RefundDetailCard
                ticket={ticket}
                refund={detail.refund}
                admin={admin}
                onChanged={reload}
              />
            )}
          </div>
        )}
      </div>
    )
  } else if (query.isError) {
    body = (
      <div className='rounded-lg border'>
        <ErrorState
          title={t('Failed to load ticket')}
          description={getRequestErrorMessage(query.error, '') || undefined}
          onRetry={() => void query.refetch()}
        />
      </div>
    )
  }

  return (
    <>
      <SectionPageLayout>
        <SectionPageLayout.Breadcrumb>
          <Button
            variant='ghost'
            size='sm'
            className='-ms-2.5'
            onClick={onBack}
          >
            <ArrowLeft className='size-3.5 rtl:rotate-180' />
            {t('Back to tickets')}
          </Button>
        </SectionPageLayout.Breadcrumb>
        <SectionPageLayout.Title>{title}</SectionPageLayout.Title>
        <SectionPageLayout.Description>{summary}</SectionPageLayout.Description>
        {!admin && (
          <SectionPageLayout.Actions>{actions}</SectionPageLayout.Actions>
        )}
        <SectionPageLayout.Content>
          <div className='space-y-4'>
            {admin && (
              <header className='flex flex-wrap items-start justify-between gap-x-4 gap-y-3'>
                <div className='min-w-0'>
                  <h2 className='text-lg font-semibold break-words'>{title}</h2>
                  <div className='text-muted-foreground text-sm'>{summary}</div>
                </div>
                <div className='flex max-w-full flex-wrap items-center gap-2'>
                  {actions}
                </div>
              </header>
            )}
            {query.isError && ticket && (
              <InlineError
                message={t('Failed to load ticket')}
                onRetry={() => void query.refetch()}
                retrying={query.isFetching}
              />
            )}
            {body}
          </div>
        </SectionPageLayout.Content>
      </SectionPageLayout>

      <ConfirmDialog
        destructive
        open={closeOpen}
        onOpenChange={(open) => {
          if (!closing) setCloseOpen(open)
        }}
        title={t('Close this ticket?')}
        desc={
          // 后端关闭工单不处理退款记录：待审核的退款照旧，额度仍冻结
          detail?.refund?.refund_status === REFUND_STATUS.PENDING
            ? t(
                'Closing does not cancel the refund request. The quota stays frozen until the request is reviewed.'
              )
            : t('You can still review the conversation history after closing.')
        }
        confirmText={t('Close ticket')}
        isLoading={closing}
        handleConfirm={() => void handleClose()}
      />
    </>
  )
}
