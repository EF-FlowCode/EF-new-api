import { createFileRoute } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'
import { TicketListPage } from '@/features/tickets/components/ticket-list-page'
import { ticketListSearchSchema } from '@/features/tickets/lib/ticket-list-view'

function UserTicketsPage() {
  const { t } = useTranslation()
  return (
    <TicketListPage
      admin={false}
      title={t('My tickets')}
      description={t(
        'Open new tickets, track support replies, and continue past conversations'
      )}
      search={Route.useSearch()}
      navigate={Route.useNavigate()}
    />
  )
}

export const Route = createFileRoute('/_authenticated/tickets/')({
  validateSearch: ticketListSearchSchema,
  component: UserTicketsPage,
})
