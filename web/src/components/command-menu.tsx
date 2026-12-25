import React from 'react'
import { useNavigate } from '@tanstack/react-router'
import { ArrowRight, ChevronRight, Settings } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { ATELIER_THEME_META } from '@/lib/atelier-themes'
import { ROLE } from '@/lib/roles'
import { useSearch } from '@/context/search-provider'
import { useTheme } from '@/context/theme-provider'
import { useActiveWorkspaceId } from '@/hooks/use-active-workspace'
import { useWorkspaceNavGroups } from '@/hooks/use-visible-nav-groups'
import { useAuthStore } from '@/stores/auth-store'
import { useStatus } from '@/hooks/use-status'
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
import {
  adminSearchEntries,
  adminTabPath,
  type AdminSearchEntry,
} from '@/features/admin/registry'
import { ScrollArea } from './ui/scroll-area'

type WorkspaceSection = {
  workspaceId: WorkspaceId
  label: string
  groups: NavGroup[]
}

export function CommandMenu() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { setTheme } = useTheme()
  const { open, setOpen } = useSearch()
  const navGroups = useWorkspaceNavGroups()
  const activeWorkspaceId = useActiveWorkspaceId()
  const hasAdminWorkspace = navGroups.admin.length > 0
  const role = useAuthStore((s) => s.auth.user?.role ?? 0)
  const { status } = useStatus()
  const ctx = { status: status as Record<string, unknown> | null }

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
    return activeWorkspaceId === WORKSPACE_IDS.SYSTEM_SETTINGS
      ? [adminSection, userSection]
      : [userSection, adminSection]
  }, [navGroups, hasAdminWorkspace, activeWorkspaceId, t])

  // Admin settings search entries: each object tab + each config section
  const adminEntries = React.useMemo<AdminSearchEntry[]>(
    () => (role >= ROLE.ADMIN ? adminSearchEntries(role, ctx) : []),
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [role]
  )

  const runCommand = React.useCallback(
    (command: () => unknown) => {
      setOpen(false)
      command()
    },
    [setOpen]
  )

  const goTo = (url: NavLink['url'], search?: NavLink['search']) => {
    runCommand(() => {
      navigate({ to: url, search: search as never })
    })
  }

  const goToAdmin = (entry: AdminSearchEntry) => {
    runCommand(() => {
      const to = adminTabPath(entry.object.id, entry.tab.id)
      const search = entry.section ? { section: entry.section.id } : undefined
      navigate({ to, search: search as never })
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
                          value={`${heading} ${navItem.title}`}
                          onSelect={() =>
                            goTo(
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
                        onSelect={() => goTo(subItem.url)}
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

          {adminEntries.length > 0 && (
            <>
              <CommandSeparator />
              <CommandGroup heading={t('Admin settings')}>
                {adminEntries.map((entry, i) => {
                  const label = entry.section
                    ? `${t(entry.tab.titleKey)} › ${t(entry.section.titleKey)}`
                    : t(entry.tab.titleKey)
                  const objectLabel = t(entry.object.titleKey)
                  return (
                    <CommandItem
                      key={`admin-entry-${i}`}
                      value={`${objectLabel} ${label} ${entry.terms.join(' ')}`}
                      onSelect={() => goToAdmin(entry)}
                    >
                      <Settings className='text-muted-foreground/80 size-3.5 shrink-0' />
                      <span className='text-muted-foreground mr-1 text-xs'>
                        {objectLabel} ›
                      </span>
                      {label}
                    </CommandItem>
                  )
                })}
              </CommandGroup>
            </>
          )}

          <CommandSeparator />
          <CommandGroup heading={t('Theme')}>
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
