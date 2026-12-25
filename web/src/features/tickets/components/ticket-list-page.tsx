import { useMemo, useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { Plus } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import type { NavigateFn } from '@/hooks/use-table-url-state'
import { Button } from '@/components/ui/button'
import type { ServerTableSearch } from '@/components/data-table/server-table-state'
import { SectionPageLayout } from '@/components/layout'
import {
  adminTicketListSearchSchema,
  TICKET_LIST_QUERY_KEY,
} from '../lib/ticket-list-view'
import { CreateTicketSheet } from './create-ticket-sheet'
import { TicketDetailPage } from './ticket-detail-page'
import { TicketsTable } from './tickets-table'

type Props = {
  /** 管理 / 客服侧（/admin/tickets/list）还是用户侧（/tickets） */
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
  const goTo = useNavigate()
  const queryClient = useQueryClient()
  const [createOpen, setCreateOpen] = useState(false)
  // 管理端路由对所有对象通用、不校验参数，这里按工单列表的规则整理一遍
  const listSearch = useMemo<ServerTableSearch>(
    () => (admin ? adminTicketListSearchSchema.parse(search) : search),
    [admin, search]
  )

  // 管理端详情和列表同一个地址，用 ?ticket= 区分：留在管理端骨架里，返回时筛选和页码还在
  const openTicketId = admin ? Number(search.ticket) : 0
  if (Number.isInteger(openTicketId) && openTicketId > 0) {
    return (
      <TicketDetailPage
        key={openTicketId}
        admin
        ticketId={openTicketId}
        onBack={() =>
          navigate({
            search: (previous) => ({ ...previous, ticket: undefined }),
          })
        }
      />
    )
  }

  const openTicket = (id: number) => {
    if (admin) {
      navigate({ search: (previous) => ({ ...previous, ticket: id }) })
      return
    }
    void goTo({ to: '/tickets/$id', params: { id: String(id) } })
  }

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
          <TicketsTable
            admin={admin}
            search={listSearch}
            navigate={navigate}
            onOpen={openTicket}
          />
        </SectionPageLayout.Content>
      </SectionPageLayout>

      {showCreate && (
        <CreateTicketSheet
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
