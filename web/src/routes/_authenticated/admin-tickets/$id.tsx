import { createFileRoute, redirect } from '@tanstack/react-router'

// eflow: 旧地址，通知邮件里的链接（service/ticket_notify.go）仍指向这里。
// 工单详情在 /admin/tickets/list?ticket=<id>，权限由 /admin 路由检查。
export const Route = createFileRoute('/_authenticated/admin-tickets/$id')({
  beforeLoad: ({ params }) => {
    const ticket = Number(params.id)
    throw redirect({
      to: '/admin/$object/$tab',
      params: { object: 'tickets', tab: 'list' },
      search: Number.isInteger(ticket) && ticket > 0 ? { ticket } : {},
      replace: true,
    })
  },
})
