import { createFileRoute, redirect } from '@tanstack/react-router'
import { adminTicketListSearchSchema } from '@/features/tickets/lib/ticket-list-view'

// eflow: 旧地址，保留筛选参数跳到 /admin/tickets/list，权限由 /admin 路由检查。
export const Route = createFileRoute('/_authenticated/admin-tickets/')({
  validateSearch: adminTicketListSearchSchema,
  beforeLoad: ({ search }) => {
    throw redirect({
      to: '/admin/$object/$tab',
      params: { object: 'tickets', tab: 'list' },
      search,
      replace: true,
    })
  },
})
