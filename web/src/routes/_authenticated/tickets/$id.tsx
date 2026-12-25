import { createFileRoute } from '@tanstack/react-router'
import { TicketDetailPage } from '@/features/tickets/components/ticket-detail-page'

function UserTicketDetailRoute() {
  const { id } = Route.useParams()
  const navigate = Route.useNavigate()
  const ticketId = Number(id)
  return (
    <TicketDetailPage
      key={id}
      ticketId={Number.isFinite(ticketId) ? ticketId : 0}
      admin={false}
      onBack={() => void navigate({ to: '/tickets' })}
    />
  )
}

export const Route = createFileRoute('/_authenticated/tickets/$id')({
  component: UserTicketDetailRoute,
})
