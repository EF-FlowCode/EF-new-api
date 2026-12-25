import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { LogOut } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { useAuthStore } from '@/stores/auth-store'
import {
  api,
  CALLER_HANDLED_REQUEST_CONFIG,
  type ApiResult,
  getRequestErrorMessage,
  unwrapApiResult,
} from '@/lib/api'
import { formatTimestampToDate } from '@/lib/format'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { InlineError } from '@/components/inline-error'
import { loginMethodLabel } from '@/features/audit-logs/lib/audit-labels'
import { SettingsSection } from '@/features/profile/components/settings-section'

interface LoginSession {
  sid: string
  current: boolean
  login_method: string
  ip: string
  user_agent: string
  created_at: number
  last_active_at: number
  last_active_ip: string
}

async function listSessions(): Promise<LoginSession[]> {
  const res = await api.get<ApiResult<{ items: LoginSession[] }>>(
    '/api/user/sessions',
    CALLER_HANDLED_REQUEST_CONFIG
  )
  return unwrapApiResult(res.data, 'Failed to load sign-in sessions').items
}

function describeAgent(ua: string) {
  if (!ua) return '—'
  const browser = /Edg\//.test(ua)
    ? 'Edge'
    : /Chrome\//.test(ua)
      ? 'Chrome'
      : /Firefox\//.test(ua)
        ? 'Firefox'
        : /Safari\//.test(ua)
          ? 'Safari'
          : ''
  const os = /Windows/.test(ua)
    ? 'Windows'
    : /Android/.test(ua)
      ? 'Android'
      : /iPhone|iPad/.test(ua)
        ? 'iOS'
        : /Mac OS X/.test(ua)
          ? 'macOS'
          : /Linux/.test(ua)
            ? 'Linux'
            : ''
  return [browser, os].filter(Boolean).join(' · ') || ua.slice(0, 60)
}

/** Lists the account's signed-in browsers and signs out one or all others. */
export function LoginSessionsPanel() {
  const { t } = useTranslation()
  const userId = useAuthStore((state) => state.auth.user?.id)
  const [busy, setBusy] = useState(false)
  const [confirm, setConfirm] = useState<LoginSession | 'others' | null>(null)

  const sessions = useQuery({
    queryKey: ['login-sessions', userId],
    queryFn: listSessions,
    meta: { handlesServerError: true },
    retry: false,
  })
  const items = sessions.data
  const others = items?.filter((item) => !item.current).length ?? 0

  const revoke = async () => {
    const target = confirm
    setConfirm(null)
    if (!target) return
    setBusy(true)
    try {
      const res =
        target === 'others'
          ? await api.post<ApiResult<null>>(
              '/api/user/sessions/revoke-others',
              undefined,
              CALLER_HANDLED_REQUEST_CONFIG
            )
          : await api.delete<ApiResult<null>>(
              `/api/user/sessions/${target.sid}`,
              CALLER_HANDLED_REQUEST_CONFIG
            )
      unwrapApiResult(res.data, 'Failed to sign out the session')
      if (target !== 'others' && target.current) {
        window.location.assign('/sign-in')
        return
      }
      toast.success(t('Signed out'))
      await sessions.refetch()
    } catch (error) {
      toast.error(
        getRequestErrorMessage(error, t('Failed to sign out the session'))
      )
    } finally {
      setBusy(false)
    }
  }

  let confirmDescription = t('The device will need to sign in again.')
  if (confirm === 'others') {
    confirmDescription = t(
      'Other devices to sign out: {{count}}. They will need to sign in again.',
      { count: others }
    )
  } else if (confirm?.current) {
    confirmDescription = t('You will be signed out of this browser.')
  }

  return (
    <>
      <SettingsSection
        title={t('Signed-in devices')}
        description={t(
          'Browsers currently signed in to your account. Sign out any you do not recognize.'
        )}
        action={
          others > 0 && (
            <Button
              type='button'
              size='sm'
              variant='outline'
              disabled={busy}
              onClick={() => setConfirm('others')}
            >
              <LogOut />
              {t('Sign out all other devices')}
            </Button>
          )
        }
        contentClassName='space-y-4'
      >
        {sessions.isError && (
          <InlineError
            message={t('Failed to load sign-in sessions')}
            onRetry={() => void sessions.refetch()}
            retrying={sessions.isFetching}
          />
        )}
        {sessions.isPending && <Skeleton className='h-32 w-full' />}
        {items && items.length > 0 && (
          <ul className='divide-y rounded-md border'>
            {items.map((item) => (
              <li
                key={item.sid}
                className='flex flex-wrap items-center justify-between gap-x-4 gap-y-3 p-3 sm:px-4'
              >
                <div className='min-w-0 flex-[1_1_16rem] space-y-1'>
                  <div className='flex flex-wrap items-center gap-2 text-sm font-medium'>
                    <span className='min-w-0 wrap-anywhere'>
                      {describeAgent(item.user_agent)}
                    </span>
                    {item.current && (
                      <Badge variant='secondary'>{t('This device')}</Badge>
                    )}
                  </div>
                  <p className='text-muted-foreground text-xs wrap-anywhere'>
                    {t('Last active')}:{' '}
                    {formatTimestampToDate(
                      item.last_active_at || item.created_at
                    )}{' '}
                    {item.last_active_ip}
                  </p>
                  <p className='text-muted-foreground text-xs wrap-anywhere'>
                    {t('Signed in at')}:{' '}
                    {formatTimestampToDate(item.created_at)} {item.ip}
                    {item.login_method &&
                      ` · ${loginMethodLabel(item.login_method, t)}`}
                  </p>
                </div>
                <Button
                  type='button'
                  size='sm'
                  variant='outline'
                  disabled={busy}
                  onClick={() => setConfirm(item)}
                >
                  <LogOut />
                  {t('Sign out')}
                </Button>
              </li>
            ))}
          </ul>
        )}
        {items && items.length === 0 && (
          <p className='text-muted-foreground py-6 text-center text-sm'>
            {t('No signed-in devices found')}
          </p>
        )}
      </SettingsSection>

      <ConfirmDialog
        open={confirm !== null}
        onOpenChange={(next) => !next && setConfirm(null)}
        title={
          confirm === 'others'
            ? t('Sign out all other devices?')
            : t('Sign out this device?')
        }
        desc={confirmDescription}
        confirmText={t('Sign out')}
        destructive
        handleConfirm={revoke}
      />
    </>
  )
}
