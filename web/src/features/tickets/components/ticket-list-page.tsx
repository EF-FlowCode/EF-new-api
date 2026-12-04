import { useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { Plus } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import type { NavigateFn } from '@/hooks/use-table-url-state'
import { Button } from '@/components/ui/button'
import type { ServerTableSearch } from '@/components/data-table/server-table-state'
import { SectionPageLayout } from '@/components/layout'
import { TICKET_LIST_QUERY_KEY } from '../lib/ticket-list-view'
import { CreateTicketDialog } from './create-ticket-dialog'
import { TicketsTable } from './tickets-table'

type Props = {
  /** 管理 / 客服侧（/admin-tickets）还是用户侧（/tickets） */
  admin: boolean
  title: string
  description: string
  /** Whether to show "New ticket" button. Customer support page hides it. */
  showCreate?: boolean
  /** 所在路由的 search 与 navigate：Route.useSearch() / Route.useNavigate() */
  search: ServerTableSearch
  navigate: NavigateFn
}

export function TicketListPage({
  admin,
  title,
  description,
  showCreate = true,
  search,
  navigate,
}: Props) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [createOpen, setCreateOpen] = useState(false)

  return (
    <>
      <SectionPageLayout>
        <SectionPageLayout.Title>{title}</SectionPageLayout.Title>
        <SectionPageLayout.Description>
          {description}
        </SectionPageLayout.Description>
        {showCreate && (
          <SectionPageLayout.Actions>
            <Button size='sm' onClick={() => setCreateOpen(true)}>
              <Plus className='h-4 w-4' />
              {t('New ticket')}
            </Button>
          </SectionPageLayout.Actions>
        )}
        <SectionPageLayout.Content>
          <TicketsTable admin={admin} search={search} navigate={navigate} />
        </SectionPageLayout.Content>
      </SectionPageLayout>

      {showCreate && (
        <CreateTicketDialog
          open={createOpen}
          onOpenChange={setCreateOpen}
          onCreated={() =>
            void queryClient.invalidateQueries({
              queryKey: TICKET_LIST_QUERY_KEY,
            })
          }
        />
      )}
    </>
  )
}
