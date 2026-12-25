import { useEffect, useRef } from 'react'
import { useTranslation } from 'react-i18next'
import { useAuthStore } from '@/stores/auth-store'
import { useIsAdmin } from '@/hooks/use-admin'
import type { NavigateFn } from '@/hooks/use-table-url-state'
import {
  DebouncedSearchInput,
  ServerDataTable,
  getSingleFilter,
  useServerTable,
} from '@/components/data-table'
import type { ServerTableSearch } from '@/components/data-table/server-table-state'
import { fetchTickets } from '../api'
import { useTicketListViewMemory } from '../hooks/use-ticket-list-view-memory'
import { useTicketStaff } from '../hooks/use-ticket-staff'
import {
  TICKET_LIST_DEFAULT_PAGE_SIZE,
  TICKET_LIST_PAGE_SIZES,
  TICKET_LIST_QUERY_KEY,
  TICKET_STATUS_TOKENS,
  TICKET_TYPE_VALUES,
  ticketStatusFromToken,
  toTicketSortField,
} from '../lib/ticket-list-view'
import {
  isTicketAdminRole,
  resolveTicketScopeView,
  ticketScopeParamForView,
  ticketScopeRequestParam,
  ticketScopeViewsForRole,
  type TicketScopeView,
} from '../lib/ticket-scope'
import { TICKET_STATUS_META, TICKET_TYPE_LABELS } from '../lib/ticket-utils'
import type { Ticket } from '../types'
import { TicketMobileCard } from './ticket-mobile-card'
import { TicketScopeSwitcher } from './ticket-scope-switcher'
import { TicketsBulkActions } from './tickets-bulk-actions'
import { useTicketsColumns } from './tickets-columns'

type TicketsTableProps = {
  /** 管理 / 客服侧（看全部用户的工单、可批量操作）还是用户侧（只看自己的） */
  admin: boolean
  /** 所在路由的 search 与 navigate（用户端、管理端是两个路由，由路由文件传入） */
  search: ServerTableSearch
  navigate: NavigateFn
  /** 点行打开工单详情 */
  onOpen: (ticketId: number) => void
}

export function TicketsTable(props: TicketsTableProps) {
  const { admin, search, navigate, onOpen } = props
  const { t } = useTranslation()
  // 导出发票只有管理员及以上能用；客服、财务能进管理端但没有这个按钮
  const canExport = useIsAdmin() && admin

  useTicketListViewMemory({ admin, search, navigate })

  // 范围视图只有管理端有：管理员是全部 / 指派给我的 / 待认领，客服、财务没有「全部」。
  // 默认视图：管理员「全部」，客服、财务「待认领」。URL 不写默认视图，发给后端的 scope 总是写明
  const role = useAuthStore((state) => state.auth.user?.role)
  const scopeView = resolveTicketScopeView(
    admin ? search.scope : undefined,
    role
  )
  const scopeParam = admin ? ticketScopeRequestParam(scopeView) : undefined

  // 负责人列表只请求一次，每行的「指派给」都从这里查名字；用户端不请求、也没有这一列
  const staffState = useTicketStaff(admin)
  const staff = admin ? staffState : undefined

  const columns = useTicketsColumns({
    selectable: admin,
    showUser: admin,
    staff,
  })

  const controller = useServerTable<Ticket>({
    queryKey: [...TICKET_LIST_QUERY_KEY, admin, scopeParam ?? null],
    queryFn: async (params, signal) => {
      const type = getSingleFilter(params, 'type')
      const companyName = params.extra.companyName
      const data = await fetchTickets(
        {
          page: params.page,
          pageSize: params.pageSize,
          status: ticketStatusFromToken(getSingleFilter(params, 'status')),
          type,
          admin,
          // 不传排序时后端按历史默认（更新时间倒序）返回
          orderBy: toTicketSortField(params.sortBy),
          order: params.sortOrder,
          companyName:
            admin && type === 'invoice' && typeof companyName === 'string'
              ? companyName
              : undefined,
          keyword: admin ? params.keyword : undefined,
          scope: scopeParam,
        },
        signal
      )
      return { items: data.items ?? [], total: data.total ?? 0 }
    },
    columns,
    search,
    navigate,
    defaultPageSize: TICKET_LIST_DEFAULT_PAGE_SIZE,
    // 关键字搜索只有管理端接口支持（工单号 / 主题 / 提交用户名）
    searchKey: admin ? 'keyword' : undefined,
    filters: [
      {
        columnId: 'status',
        title: t('Status'),
        options: TICKET_STATUS_TOKENS.map((token) => {
          const status = ticketStatusFromToken(token)
          return {
            value: token,
            label: status ? t(TICKET_STATUS_META[status].labelKey) : token,
          }
        }),
      },
      {
        columnId: 'type',
        title: t('Type'),
        options: TICKET_TYPE_VALUES.map((type) => ({
          value: type,
          label: t(TICKET_TYPE_LABELS[type]),
        })),
      },
    ],
    extraKeys: admin ? ['companyName'] : undefined,
    sorting: 'url',
    enableRowSelection: admin,
    getRowId: (ticket) => String(ticket.id),
    initialColumnVisibility: { created_time: false },
    columnVisibilityKey: admin ? 'admin-tickets' : 'tickets',
    errorMessage: t('Failed to load tickets'),
  })

  // 范围不在骨架的查询参数里，骨架不知道它变了；切换后之前勾选的工单已不在视野里，这里清掉勾选
  const { table } = controller
  const selectionScopeRef = useRef(scopeParam)
  useEffect(() => {
    if (selectionScopeRef.current === scopeParam) return
    selectionScopeRef.current = scopeParam
    table.resetRowSelection()
  }, [scopeParam, table])

  const changeScope = (view: TicketScopeView) => {
    navigate({
      search: (previous) => ({
        ...previous,
        page: undefined,
        scope: ticketScopeParamForView(view, role),
      }),
    })
  }

  // 公司名称只对发票工单生效。直接读 URL 判断，不经表格状态（它比 URL 晚一拍同步）
  const invoiceView = search.type === 'invoice'
  const companyName =
    admin && typeof search.companyName === 'string' ? search.companyName : ''

  // 类型切走后把残留的公司名称从 URL 里去掉，切回发票时不会带着旧的搜索词
  useEffect(() => {
    if (!companyName || invoiceView) return
    navigate({
      replace: true,
      search: (previous) => ({ ...previous, companyName: undefined }),
    })
  }, [companyName, invoiceView, navigate])

  // 搜索框在管理端一直显示：按公司名称搜索时自动把类型切到发票，回到第一页
  const searchCompany = (value: string) => {
    if (!value) {
      controller.setExtra({ companyName: '' })
      return
    }
    navigate({
      search: (previous) => ({
        ...previous,
        page: undefined,
        type: 'invoice',
        companyName: value,
      }),
    })
  }

  const filtered =
    controller.params.keyword !== '' ||
    Object.keys(controller.params.filters).length > 0 ||
    controller.hasAdditionalFilters
  let emptyDescription: string | undefined
  if (filtered) {
    emptyDescription = t('Try a different keyword or filter.')
  } else if (!admin) {
    emptyDescription = t(
      'Create a ticket to ask a question or request a refund.'
    )
  } else if (scopeView === 'unassigned' && !isTicketAdminRole(role)) {
    // 客服、财务的待认领只含自己所在分配规则对应的类型，空的时候说明一下范围
    emptyDescription = t(
      'Only unassigned tickets of the types you handle are listed'
    )
  }

  return (
    <>
      <ServerDataTable
        controller={controller}
        // 管理端有两个搜索框：这个搜工单本身，旁边那个只搜发票抬头，占位文字各自写明
        searchPlaceholder={t('Search ticket ID, subject or username')}
        viewSwitcher={
          admin ? (
            <TicketScopeSwitcher
              views={ticketScopeViewsForRole(role)}
              value={scopeView}
              onChange={changeScope}
            />
          ) : undefined
        }
        toolbarFilters={
          admin ? (
            <DebouncedSearchInput
              value={companyName}
              onCommit={searchCompany}
              placeholder={t('Search invoice title')}
              className='h-9 w-full sm:h-8 sm:w-48'
            />
          ) : undefined
        }
        showRefresh
        emptyTitle={filtered ? t('No matching results') : t('No tickets')}
        emptyDescription={emptyDescription}
        onRowClick={(ticket) => onOpen(ticket.id)}
        renderMobileCard={(row) => (
          <TicketMobileCard
            row={row}
            selectable={admin}
            showUser={admin}
            staff={staff}
          />
        )}
        pageSizeOptions={TICKET_LIST_PAGE_SIZES}
      />
      {/* 不走 ServerDataTable 的 bulkActions：那个插槽只在桌面端渲染，手机上也要能批量操作 */}
      {admin && (
        <TicketsBulkActions
          table={controller.table}
          canExport={canExport}
          invoiceView={invoiceView}
          isFetching={controller.isFetching}
          onClosed={controller.refresh}
        />
      )}
    </>
  )
}
