import React from 'react'
import { useNavigate } from '@tanstack/react-router'
import { ArrowRight, ChevronRight } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { ATELIER_THEME_META } from '@/lib/atelier-themes'
import { useSearch } from '@/context/search-provider'
import { useTheme } from '@/context/theme-provider'
import {
  switchWorkspace,
  useActiveWorkspaceId,
} from '@/hooks/use-active-workspace'
import { useWorkspaceNavGroups } from '@/hooks/use-visible-nav-groups'
import {
  CommandDialog,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
  CommandSeparator,
} from '@/components/ui/command'
import {
  WORKSPACE_IDS,
  type WorkspaceId,
} from '@/components/layout/lib/workspace-registry'
import type { NavGroup, NavLink } from '@/components/layout/types'
import { ScrollArea } from './ui/scroll-area'

type WorkspaceSection = {
  workspaceId: WorkspaceId
  /** 工作区名，拼在分组标题前；只有一个工作区时为空 */
  label: string
  groups: NavGroup[]
}

export function CommandMenu() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { setTheme } = useTheme()
  const { open, setOpen } = useSearch()
  // 同时列出两个工作区里当前用户能看到的页面（与侧栏同一套过滤：角色 minRole、侧栏模块
  // 设置、访客公开页），不用先切工作区再搜。没有管理权限的用户只有用户工作区一组。
  const navGroups = useWorkspaceNavGroups()
  const activeWorkspaceId = useActiveWorkspaceId()
  const hasAdminWorkspace = navGroups.admin.length > 0

  const sections = React.useMemo<WorkspaceSection[]>(() => {
    const userSection: WorkspaceSection = {
      workspaceId: WORKSPACE_IDS.DEFAULT,
      label: hasAdminWorkspace ? t('Console') : '',
      groups: navGroups.user,
    }
    if (!hasAdminWorkspace) return [userSection]
    const adminSection: WorkspaceSection = {
      workspaceId: WORKSPACE_IDS.SYSTEM_SETTINGS,
      label: t('Admin console'),
      groups: navGroups.admin,
    }
    // 当前所在的工作区排在前面
    return activeWorkspaceId === WORKSPACE_IDS.SYSTEM_SETTINGS
      ? [adminSection, userSection]
      : [userSection, adminSection]
  }, [navGroups, hasAdminWorkspace, activeWorkspaceId, t])

  const runCommand = React.useCallback(
    (command: () => unknown) => {
      setOpen(false)
      command()
    },
    [setOpen]
  )

  // 选中条目时显式切到它所在的工作区：日志、看板等页面两个工作区共用同一个地址，
  // 侧栏显示哪一边由这份记录决定。
  const goTo = (
    workspaceId: WorkspaceId,
    url: NavLink['url'],
    search?: NavLink['search']
  ) => {
    runCommand(() => {
      if (hasAdminWorkspace) switchWorkspace(workspaceId)
      // url 是运行时字符串，路由的 search 类型推不出来；各路由的 validateSearch 会校验
      navigate({ to: url, search: search as never })
    })
  }

  return (
    <CommandDialog modal open={open} onOpenChange={setOpen}>
      <CommandInput placeholder={t('Type a command or search...')} />
      <CommandList>
        <ScrollArea type='hover' className='h-72 pe-1'>
          <CommandEmpty>{t('No results found.')}</CommandEmpty>
          {sections.map((section) =>
            section.groups.map((group) => {
              const heading = section.label
                ? `${section.label} · ${group.title}`
                : group.title
              return (
                <CommandGroup
                  key={`${section.workspaceId}-${group.id || group.title}`}
                  heading={heading}
                >
                  {group.items.map((navItem, i) => {
                    if (navItem.url)
                      return (
                        <CommandItem
                          key={`${navItem.url}-${i}`}
                          // 同名页面在两个工作区各有一条（如使用日志），value 带上
                          // 工作区和分组才唯一；也因此能按工作区名、分组名搜
                          value={`${heading} ${navItem.title}`}
                          onSelect={() =>
                            goTo(
                              section.workspaceId,
                              navItem.url,
                              'search' in navItem ? navItem.search : undefined
                            )
                          }
                        >
                          <div className='flex size-4 items-center justify-center'>
                            <ArrowRight className='text-muted-foreground/80 size-2' />
                          </div>
                          {navItem.title}
                        </CommandItem>
                      )

                    return navItem.items?.map((subItem, i) => (
                      <CommandItem
                        key={`${navItem.title}-${subItem.url}-${i}`}
                        value={`${heading} ${navItem.title} ${subItem.title}`}
                        onSelect={() => goTo(section.workspaceId, subItem.url)}
                      >
                        <div className='flex size-4 items-center justify-center'>
                          <ArrowRight className='text-muted-foreground/80 size-2' />
                        </div>
                        {navItem.title} <ChevronRight /> {subItem.title}
                      </CommandItem>
                    ))
                  })}
                </CommandGroup>
              )
            })
          )}
          <CommandSeparator />
          <CommandGroup heading='Theme'>
            {ATELIER_THEME_META.map((meta) => (
              <CommandItem
                key={meta.value}
                onSelect={() => runCommand(() => setTheme(meta.value))}
              >
                <span
                  className='inline-block size-3 rounded-full ring-1 ring-black/10'
                  style={{ backgroundColor: meta.swatchColor }}
                />
                <span>{meta.label}</span>
              </CommandItem>
            ))}
          </CommandGroup>
        </ScrollArea>
      </CommandList>
    </CommandDialog>
  )
}
