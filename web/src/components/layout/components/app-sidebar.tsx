import { useEffect, useMemo } from 'react'
import { Link, useLocation } from '@tanstack/react-router'
import { Megaphone, Shield } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { useAuthStore } from '@/stores/auth-store'
import { ROLE } from '@/lib/roles'
import { cn } from '@/lib/utils'
import { useLayout } from '@/context/layout-provider'
import { useActiveWorkspaceId } from '@/hooks/use-active-workspace'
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
  SidebarRail,
  useSidebar,
} from '@/components/ui/sidebar'
import { NotificationPopover } from '@/components/notification-popover'
import { useAdminTodo } from '@/features/admin/hooks/use-admin-todo'
import { WORKSPACE_IDS } from '../lib/workspace-registry'
import type { NavGroup as NavGroupType } from '../types'
import { NavGroup } from './nav-group'
import { WorkspaceSwitcher } from './workspace-switcher'

/**
 * eflow: 主侧栏底部"管理员"快捷入口——仅 ROLE.SUPPORT+ 登录用户可见，且只在用户端显示。
 * 管理端落 /admin（按角色进第一个能看的对象）。
 */
function AdminEntryButton() {
  const { t } = useTranslation()
  const { state } = useSidebar()
  const collapsed = state === 'collapsed'
  return (
    <Button
      asChild
      variant='outline'
      size={collapsed ? 'icon' : 'sm'}
      className={collapsed ? 'w-full' : 'w-full justify-start gap-2'}
      title={t('Admin')}
    >
      <Link to='/admin'>
        <Shield className='size-4 shrink-0' />
        {!collapsed && <span>{t('Admin')}</span>}
      </Link>
    </Button>
  )
}

// 每次页面加载最多自动展开一次（侧栏在路由切换时会重新挂载）。
let announcementsAutoOpened = false

/**
 * eflow: 侧栏左下角"公告"入口，点开为气泡面板。有未读的通知或公告时，桌面端自动展开
 * 一次并全部标记已读；手机端侧栏收起时只显示未读数。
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

/**
 * Application sidebar component
 * 显示当前工作区的导航菜单：用户端按侧栏模块配置 / 角色过滤；管理端是 10 个对象，对象后面显示待办数。查找页面与设置项用 Ctrl K。
 */
export function AppSidebar() {
  const { collapsible, variant } = useLayout()
  const { pathname } = useLocation()
  const userRole = useAuthStore((state) => state.auth.user?.role)
  const isGuest = useAuthStore((state) => !state.auth.user)
  const sidebarData = useSidebarData()
  const visibleNavGroups = useVisibleNavGroups()
  const activeWorkspaceId = useActiveWorkspaceId()
  const inAdminWorkspace = activeWorkspaceId === WORKSPACE_IDS.SYSTEM_SETTINGS
  const todo = useAdminTodo(inAdminWorkspace)

  const navGroups = useMemo<NavGroupType[]>(
    () =>
      visibleNavGroups.map((group) => ({
        ...group,
        items: group.items.map((item) => {
          const count = item.badgeKey ? todo[item.badgeKey] : undefined
          return count && count > 0
            ? { ...item, badge: count > 99 ? '99+' : String(count) }
            : item
        }),
      })),
    [visibleNavGroups, todo]
  )

  const role = userRole ?? 0
  const showAdminEntry = !isGuest && role >= ROLE.SUPPORT && !inAdminWorkspace

  // 选中项被底部区域挡住时滚进可见区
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
        {navGroups.map((props) => (
          <NavGroup key={props.id || props.title} {...props} />
        ))}
      </SidebarContent>
      <SidebarFooter>
        <div className='flex flex-col gap-2 p-2'>
          <AnnouncementEntry />
          {showAdminEntry && <AdminEntryButton />}
        </div>
      </SidebarFooter>
      <SidebarRail />
    </Sidebar>
  )
}
