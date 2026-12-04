import { useEffect, useMemo, useState } from 'react'
import { Link, useLocation } from '@tanstack/react-router'
import { Megaphone, Search, Shield } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { useAuthStore } from '@/stores/auth-store'
import { ROLE } from '@/lib/roles'
import { cn } from '@/lib/utils'
import { useLayout } from '@/context/layout-provider'
import {
  switchWorkspace,
  useActiveWorkspaceId,
  useRememberWorkspaceOnNavigation,
} from '@/hooks/use-active-workspace'
import { useNotifications } from '@/hooks/use-notifications'
import { useSidebarData } from '@/hooks/use-sidebar-data'
import { useVisibleNavGroups } from '@/hooks/use-visible-nav-groups'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarHeader,
  SidebarInput,
  SidebarRail,
  useSidebar,
} from '@/components/ui/sidebar'
import { NotificationPopover } from '@/components/notification-popover'
import { WORKSPACE_IDS } from '../lib/workspace-registry'
import type { NavGroup as NavGroupType, NavItem } from '../types'
import { NavGroup } from './nav-group'
import { WorkspaceSwitcher } from './workspace-switcher'

/**
 * Application sidebar component
 * 显示当前工作区的导航菜单。工作区由 useActiveWorkspaceId 判定（路径 + 角色 +
 * 上一次所在的工作区），菜单按 hooks/use-visible-nav-groups.ts 的规则过滤。
 */
function filterNavGroupsByQuery(
  groups: NavGroupType[],
  query: string
): NavGroupType[] {
  const q = query.trim().toLowerCase()
  if (!q) return groups

  const matches = (text: string | undefined) =>
    !!text && text.toLowerCase().includes(q)

  const filtered: NavGroupType[] = []
  for (const group of groups) {
    if (matches(group.title)) {
      filtered.push(group)
      continue
    }
    const items: NavItem[] = []
    for (const item of group.items) {
      if ('items' in item && item.items) {
        const subs = item.items.filter((s) => matches(s.title))
        if (subs.length > 0) {
          items.push({ ...item, items: subs })
          continue
        }
      }
      if (matches(item.title)) items.push(item)
    }
    if (items.length > 0) filtered.push({ ...group, items })
  }
  return filtered
}

function SidebarSearch({
  value,
  onChange,
}: {
  value: string
  onChange: (v: string) => void
}) {
  const { t } = useTranslation()
  const { state } = useSidebar()
  if (state === 'collapsed') return null
  return (
    <div className='relative px-2 py-1.5'>
      <Search className='text-muted-foreground pointer-events-none absolute start-4 top-1/2 size-4 -translate-y-1/2' />
      <SidebarInput
        type='search'
        placeholder={t('Search menu...')}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        className='h-8 ps-8 text-xs'
      />
    </div>
  )
}

/**
 * eflow: 主侧栏底部"管理员"快捷入口——仅 ROLE.SUPPORT+ 登录用户可见，且只在主
 * workspace 显示（已经在 admin workspace 里就不再显示这个按钮，避免噪音）。
 * 折叠态显图标 only；展开态显图标 + 文案。
 */
function AdminEntryButton() {
  const { t } = useTranslation()
  const { state } = useSidebar()
  const collapsed = state === 'collapsed'
  // 落地页与 workspace 切换器一致：管理员进渠道，客服/财务进工单后台（/channels 要 ADMIN）
  const role = useAuthStore((s) => s.auth.user?.role ?? 0)
  const target = role >= ROLE.ADMIN ? '/channels' : '/admin-tickets'
  // 落地页是管理端专属路径，点击时仍显式切换并记住：之后进共用页面沿用管理工作区
  return (
    <Button
      asChild
      variant='outline'
      size={collapsed ? 'icon' : 'sm'}
      className={collapsed ? 'w-full' : 'w-full justify-start gap-2'}
      title={t('Admin')}
    >
      <Link
        to={target}
        onClick={() => switchWorkspace(WORKSPACE_IDS.SYSTEM_SETTINGS)}
      >
        <Shield className='size-4 shrink-0' />
        {!collapsed && <span>{t('Admin')}</span>}
      </Link>
    </Button>
  )
}

// 每次页面加载最多自动展开一次（侧栏在路由切换时会重新挂载）。
let announcementsAutoOpened = false

/**
 * eflow: 侧栏左下角"公告"入口，样式与"管理员"入口一致，点开为上游样式的气泡面板。
 * 有未读的通知或公告时，桌面端自动展开一次并全部标记已读；手机端侧栏收起时只显示未读数。
 */
function AnnouncementEntry() {
  const { t } = useTranslation()
  const { state, isMobile } = useSidebar()
  const collapsed = state === 'collapsed' && !isMobile
  const notifications = useNotifications()
  const { loading, unreadCount, unreadNoticeCount, openPopover } = notifications

  useEffect(() => {
    if (announcementsAutoOpened || isMobile || loading || unreadCount === 0) {
      return
    }
    announcementsAutoOpened = true
    openPopover(unreadNoticeCount > 0 ? 'notice' : 'announcements', {
      markAll: true,
    })
  }, [isMobile, loading, unreadCount, unreadNoticeCount, openPopover])

  const unreadLabel = unreadCount > 99 ? '99+' : String(unreadCount)

  return (
    <NotificationPopover
      open={notifications.popoverOpen}
      onOpenChange={notifications.setPopoverOpen}
      activeTab={notifications.activeTab}
      onTabChange={notifications.setActiveTab}
      notice={notifications.notice}
      announcements={notifications.announcements}
      loading={notifications.loading}
      side={isMobile ? 'top' : 'right'}
      align='end'
    >
      <Button
        variant='outline'
        size={collapsed ? 'icon' : 'sm'}
        className={cn(
          'relative',
          collapsed ? 'w-full' : 'w-full justify-start gap-2'
        )}
        title={t('Announcements')}
        aria-label={t('Announcements')}
      >
        <Megaphone className='size-4 shrink-0' />
        {!collapsed && <span>{t('Announcements')}</span>}
        {unreadCount > 0 &&
          (collapsed ? (
            <span className='bg-destructive absolute top-1 right-1 size-2 rounded-full' />
          ) : (
            <Badge
              variant='destructive'
              className='ms-auto h-5 min-w-5 justify-center rounded-full px-1 text-[10px] font-semibold tabular-nums'
            >
              {unreadLabel}
            </Badge>
          ))}
      </Button>
    </NotificationPopover>
  )
}

export function AppSidebar() {
  const { t } = useTranslation()
  const { collapsible, variant } = useLayout()
  const { pathname } = useLocation()
  const userRole = useAuthStore((state) => state.auth.user?.role)
  const isGuest = useAuthStore((state) => !state.auth.user)
  const sidebarData = useSidebarData()
  const [query, setQuery] = useState('')

  // 当前工作区的分组，已按侧栏模块配置 / 角色（minRole）/ 访客公开页过滤，
  // 与控制台搜索共用同一过滤（详见 hooks/use-visible-nav-groups.ts）。
  const visibleNavGroups = useVisibleNavGroups()
  const activeWorkspaceId = useActiveWorkspaceId()
  // 进入管理端 / 用户端专属页面时记住所在工作区，共用页面（日志、看板等）沿用这份记录
  useRememberWorkspaceOnNavigation()

  const currentNavGroups = useMemo(
    () => filterNavGroupsByQuery(visibleNavGroups, query),
    [visibleNavGroups, query]
  )

  // eflow: 主侧栏 Footer 入口
  //   - 所有人：「公告」入口（原右上角铃铛挪到这里）
  //   - 访客：只有公告；登录入口统一在顶栏右上角，侧栏不再重复一个
  //   - 登录 + SUPPORT+ + 当前在主 workspace：「管理员」快捷按钮 + 菜单搜索
  //   - 登录 + 已在 admin workspace：仅菜单搜索（避免按钮自指）
  //   - 登录 + 普通用户：仅菜单搜索（看不到 admin 入口）
  const role = userRole ?? 0
  const inAdminWorkspace = activeWorkspaceId === WORKSPACE_IDS.SYSTEM_SETTINGS
  const showAdminEntry = !isGuest && role >= ROLE.SUPPORT && !inAdminWorkspace

  // 选中项在侧栏底部被 Footer 挡住时滚进可见区
  useEffect(() => {
    const frame = requestAnimationFrame(() => {
      document
        .querySelector<HTMLElement>(
          "[data-sidebar='content'] [data-active='true']"
        )
        ?.scrollIntoView({ block: 'nearest' })
    })
    return () => cancelAnimationFrame(frame)
  }, [pathname])

  return (
    <Sidebar collapsible={collapsible} variant={variant}>
      <SidebarHeader>
        <WorkspaceSwitcher workspaces={sidebarData.workspaces} />
      </SidebarHeader>
      <SidebarContent>
        {currentNavGroups.map((props) => {
          const key = props.id || props.title
          return <NavGroup key={key} {...props} />
        })}
        {query && currentNavGroups.length === 0 && (
          <div className='text-muted-foreground px-4 py-6 text-center text-xs'>
            {t('No matches')}
          </div>
        )}
      </SidebarContent>
      <SidebarFooter>
        <div className='flex flex-col gap-2 p-2'>
          <AnnouncementEntry />
          {showAdminEntry && <AdminEntryButton />}
        </div>
        {!isGuest && <SidebarSearch value={query} onChange={setQuery} />}
      </SidebarFooter>
      <SidebarRail />
    </Sidebar>
  )
}
