import { createFileRoute, redirect } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'
import { useAuthStore } from '@/stores/auth-store'
import { TicketListPage } from '@/features/tickets/components/ticket-list-page'
import { adminTicketListSearchSchema } from '@/features/tickets/lib/ticket-list-view'

const STAFF_MIN_ROLE = 5 // role>=5 means customer support per backend

function AdminTicketsPage() {
  const { t } = useTranslation()
  return (
    <TicketListPage
      admin
      title={t('Ticket admin')}
      description={t('Triage, reply to, and resolve tickets across all users')}
      showCreate={false}
      search={Route.useSearch()}
      navigate={Route.useNavigate()}
    />
  )
}

export const Route = createFileRoute('/_authenticated/admin-tickets/')({
  validateSearch: adminTicketListSearchSchema,
  beforeLoad: () => {
    const { auth } = useAuthStore.getState()
    if (!auth.user || (auth.user.role ?? 0) < STAFF_MIN_ROLE) {
      throw redirect({ to: '/403' })
    }
  },
  component: AdminTicketsPage,
})
