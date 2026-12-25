// eflow: 工单列表标签 — /admin/tickets/list
import { useSearch, useNavigate } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'
import { TicketListPage } from '@/features/tickets/components/ticket-list-page'

export default function TicketsListTab() {
  const { t } = useTranslation()
  const search = useSearch({ strict: false })
  const navigate = useNavigate()
  return (
    <TicketListPage
      admin
      title={t('Ticket admin')}
      description={t('Triage, reply to, and resolve tickets across all users')}
      showCreate={false}
      search={search as Parameters<typeof TicketListPage>[0]['search']}
      navigate={navigate as Parameters<typeof TicketListPage>[0]['navigate']}
    />
  )
}
