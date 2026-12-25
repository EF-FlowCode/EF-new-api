import { useEffect, useRef, type ReactNode } from 'react'
import { Link, useSearch } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'
import { useAuthStore } from '@/stores/auth-store'
import { cn } from '@/lib/utils'
import { useStatus } from '@/hooks/use-status'
import { Skeleton } from '@/components/ui/skeleton'
import { InlineError } from '@/components/inline-error'
import { SectionPageLayout } from '@/components/layout'
import { AccessTokensPanel } from '@/features/security/components/access-tokens-panel'
import { LoginSessionsPanel } from '@/features/security/components/login-sessions-panel'
import {
  DeleteAccountCard,
  PasswordCard,
} from './components/account-security-cards'
import { CheckinCalendarCard } from './components/checkin-calendar-card'
import { PasskeyCard } from './components/passkey-card'
import { ProfileHeader } from './components/profile-header'
import { SidebarModulesCard } from './components/sidebar-modules-card'
import { AccountBindingsTab } from './components/tabs/account-bindings-tab'
import { NotificationTab } from './components/tabs/notification-tab'
import { TwoFACard } from './components/two-fa-card'
import type { ProfileTab } from './constants'
import { useProfile } from './hooks'
import type { UserProfile } from './types'

export function Profile() {
  const { t } = useTranslation()
  const search = useSearch({ from: '/_authenticated/profile/' })
  const {
    profile,
    loading,
    error,
    fetchProfile,
    refreshProfile,
    patchProfile,
    patchSettings,
  } = useProfile()
  const { status } = useStatus()
  const permissions = useAuthStore((s) => s.auth.user?.permissions)
  const canConfigureSidebar = permissions?.sidebar_settings !== false

  const tabs: { id: ProfileTab; label: string }[] = [
    { id: 'profile', label: t('Profile & bindings') },
    { id: 'security', label: t('Security') },
    { id: 'tokens', label: t('Access tokens') },
    { id: 'sessions', label: t('Signed-in devices') },
    { id: 'notifications', label: t('Notifications & preferences') },
  ]
  if (canConfigureSidebar) tabs.push({ id: 'sidebar', label: t('Sidebar') })
  const active = tabs.find((tab) => tab.id === search.tab)?.id ?? 'profile'

  /** 需要账号资料的内容：读到之前不渲染表单，失败时给重试。 */
  const withProfile = (render: (profile: UserProfile) => ReactNode) => {
    if (profile) return render(profile)
    if (loading || !error) return <Skeleton className='h-48 w-full' />
    return (
      <div className='rounded-lg border p-4 sm:p-5'>
        <InlineError
          message={t('Failed to load profile')}
          onRetry={() => void fetchProfile()}
        />
      </div>
    )
  }

  const content: Record<ProfileTab, () => ReactNode> = {
    profile: () => (
      <div className='space-y-4'>
        {status?.checkin_enabled === true && <CheckinCalendarCard />}
        {withProfile((loaded) => (
          <>
            <ProfileHeader profile={loaded} />
            <AccountBindingsTab
              profile={loaded}
              onUpdate={() => void refreshProfile()}
            />
          </>
        ))}
      </div>
    ),
    security: () => (
      <div className='grid gap-4 @3xl/content:grid-cols-2'>
        {withProfile((loaded) => (
          <PasswordCard username={loaded.username} />
        ))}
        <TwoFACard />
        <PasskeyCard />
        {profile && <DeleteAccountCard username={profile.username} />}
      </div>
    ),
    tokens: () => <AccessTokensPanel />,
    sessions: () => <LoginSessionsPanel />,
    notifications: () =>
      withProfile((loaded) => (
        <NotificationTab profile={loaded} onSettingsSaved={patchSettings} />
      )),
    sidebar: () =>
      withProfile((loaded) => (
        <SidebarModulesCard
          profile={loaded}
          onSaved={(sidebar_modules) => patchProfile({ sidebar_modules })}
        />
      )),
  }

  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>{t('Profile')}</SectionPageLayout.Title>
      <SectionPageLayout.Content>
        <ProfileTabs tabs={tabs} active={active} />
        <div className='pt-4'>{content[active]()}</div>
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}

function ProfileTabs(props: {
  tabs: { id: ProfileTab; label: string }[]
  active: ProfileTab
}) {
  const { t, i18n } = useTranslation()
  const navRef = useRef<HTMLElement>(null)

  // 手机上标签一行放不下，直达靠后的标签、切换语言后标签变宽时，把当前标签滚到可见位置
  useEffect(() => {
    navRef.current
      ?.querySelector('[aria-current="page"]')
      ?.scrollIntoView({ block: 'nearest', inline: 'center' })
  }, [props.active, i18n.language])

  return (
    <nav
      ref={navRef}
      aria-label={t('Profile')}
      className='flex gap-1 overflow-x-auto border-b'
    >
      {props.tabs.map((tab) => {
        const active = tab.id === props.active
        return (
          <Link
            key={tab.id}
            to='/profile'
            search={tab.id === 'profile' ? {} : { tab: tab.id }}
            // 默认的部分匹配会把不带参数的第一个标签也标成当前页
            activeOptions={{ exact: true, includeSearch: true }}
            aria-current={active ? 'page' : undefined}
            className={cn(
              'focus-visible:ring-ring shrink-0 border-b-2 px-3 py-2 text-sm whitespace-nowrap transition-colors outline-none focus-visible:ring-2 focus-visible:ring-inset',
              active
                ? 'border-primary text-primary font-semibold'
                : 'text-muted-foreground hover:text-foreground border-transparent'
            )}
          >
            {tab.label}
          </Link>
        )
      })}
    </nav>
  )
}
