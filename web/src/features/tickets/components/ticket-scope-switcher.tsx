import { useTranslation } from 'react-i18next'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import type { TicketScopeView } from '../lib/ticket-scope'

const SCOPE_VIEW_LABELS: Record<TicketScopeView, string> = {
  all: 'All',
  mine: 'Assigned to me',
  unassigned: 'Unclaimed',
}

type TicketScopeSwitcherProps = {
  /** 当前角色能用的视图（ticketScopeViewsForRole 的结果） */
  views: readonly TicketScopeView[]
  value: TicketScopeView
  onChange: (view: TicketScopeView) => void
}

/** 管理端工单列表的范围切换：全部（仅管理员）/ 指派给我的 / 待认领 */
export function TicketScopeSwitcher(props: TicketScopeSwitcherProps) {
  const { views, value, onChange } = props
  const { t } = useTranslation()

  return (
    <Tabs
      value={value}
      onValueChange={(next) => {
        const view = views.find((candidate) => candidate === next)
        if (view) onChange(view)
      }}
    >
      <TabsList aria-label={t('View scope')}>
        {views.map((view) => (
          <TabsTrigger key={view} value={view}>
            {t(SCOPE_VIEW_LABELS[view])}
          </TabsTrigger>
        ))}
      </TabsList>
    </Tabs>
  )
}
