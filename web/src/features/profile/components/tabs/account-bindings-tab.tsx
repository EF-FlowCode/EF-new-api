import { useEffect, useMemo, useState, useCallback, useRef } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { Mail, Shield, Send, Link2, Unlink } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import {
  IconDiscord,
  IconGithub,
  IconLinuxDo,
  IconWeChat,
} from '@/assets/brand-icons'
import {
  handleGitHubOAuth,
  handleOIDCOAuth,
  handleDiscordOAuth,
  handleLinuxDOOAuth,
  handleCustomOAuthBinding,
  setOAuthBindProofProvider,
  handleTelegramOAuthBinding,
  indexCustomOAuthBindings,
  type CustomOAuthBinding,
} from '@/lib/oauth'
import { STATUS_QUERY_KEY } from '@/lib/status-query'
import { useDialogs } from '@/hooks/use-dialog'
import { useStatus } from '@/hooks/use-status'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { InlineError } from '@/components/inline-error'
import { StatusBadge } from '@/components/status-badge'
import { OAUTH_BIND_STORAGE_KEY } from '@/features/auth/constants'
import {
  SecureVerificationDialog,
  useSecureVerification,
  type SecurityProof,
} from '@/features/auth/secure-verification'
import type { CustomOAuthProviderInfo } from '@/features/auth/types'
import { getSelfOAuthBindings, unbindCustomOAuth } from '../../api'
import type { UserProfile, BindingItem } from '../../types'
import { EmailBindDialog } from '../dialogs/email-bind-dialog'
import { TelegramBindDialog } from '../dialogs/telegram-bind-dialog'
import { WeChatBindDialog } from '../dialogs/wechat-bind-dialog'
import { SettingsSection } from '../settings-section'

// ============================================================================
// Account Bindings Tab Component
// ============================================================================

interface AccountBindingsTabProps {
  profile: UserProfile
  onUpdate: () => void
}

type DialogKey = 'email' | 'wechat' | 'telegram'

export function AccountBindingsTab({
  profile,
  onUpdate,
}: AccountBindingsTabProps) {
  const { t } = useTranslation()
  const dialogs = useDialogs<DialogKey>()
  const { status, loading } = useStatus()
  const queryClient = useQueryClient()
  // null 表示还没读到，不能当成「未绑定」
  const [customBindings, setCustomBindings] = useState<
    CustomOAuthBinding[] | null
  >(null)
  const [customError, setCustomError] = useState(false)
  const [unbindTarget, setUnbindTarget] = useState<CustomOAuthBinding | null>(
    null
  )
  const [unbinding, setUnbinding] = useState(false)

  const customProviders = status?.custom_oauth_providers as
    | CustomOAuthProviderInfo[]
    | undefined
  const customBindingsByProviderId = useMemo(
    () => indexCustomOAuthBindings(customBindings ?? []),
    [customBindings]
  )

  const fetchCustomBindings = useCallback(async () => {
    if (!customProviders || customProviders.length === 0) return
    try {
      const res = await getSelfOAuthBindings()
      if (res.success) setCustomBindings(res.data ?? [])
      setCustomError(!res.success)
    } catch {
      setCustomError(true)
    }
  }, [customProviders])

  useEffect(() => {
    fetchCustomBindings()
  }, [fetchCustomBindings])

  const verification = useSecureVerification()
  const { startVerification, cancel: cancelVerification } = verification
  const pendingBindProof = useRef<((proof: string | null) => void) | null>(null)

  // Third-party bindings need a proof bound to the provider; the OAuth helper
  // asks for it through this provider before requesting the bind state.
  useEffect(() => {
    setOAuthBindProofProvider(
      (provider) =>
        new Promise<string | null>((resolve) => {
          pendingBindProof.current = resolve
          void startVerification(
            async (proof?: SecurityProof) => {
              pendingBindProof.current = null
              resolve(proof?.proof_token ?? null)
            },
            {
              operation: {
                scope: 'account.binding.bind',
                context: { provider },
              },
              description: t(
                'Confirm your identity before linking this account.'
              ),
            }
          ).then((started) => {
            if (!started) {
              pendingBindProof.current = null
              resolve(null)
            }
          })
        })
    )
    return () => setOAuthBindProofProvider(null)
  }, [startVerification, t])

  const handleUnbindCustom = async () => {
    if (!unbindTarget) return
    const target = unbindTarget
    const submit = async (proof?: SecurityProof) => {
      const res = await unbindCustomOAuth(
        target.provider_id,
        proof?.proof_token
      )
      if (res.success) {
        toast.success(
          t('Unbound {{provider}}', {
            provider: target.provider_name,
          })
        )
        await fetchCustomBindings()
        onUpdate()
      } else {
        toast.error(res.message || t('Unbind failed'))
      }
    }

    setUnbinding(true)
    try {
      await verification.startVerification(submit, {
        operation: {
          scope: 'account.binding.unbind',
          context: { provider_id: target.provider_id },
        },
        description: t('Confirm your identity before unlinking this account.'),
      })
    } catch {
      toast.error(t('Unbind failed'))
    } finally {
      setUnbinding(false)
      setUnbindTarget(null)
    }
  }

  const handleBindCustomOAuth = (provider: CustomOAuthProviderInfo) => {
    void handleCustomOAuthBinding(provider)
  }

  useEffect(() => {
    if (typeof window === 'undefined') return

    const handleStorage = (event: StorageEvent) => {
      if (event.key !== OAUTH_BIND_STORAGE_KEY || !event.newValue) return
      try {
        const payload = JSON.parse(event.newValue) as {
          status?: string
          provider?: string
          timestamp?: number
        }
        if (payload?.status === 'success') {
          onUpdate()
          void fetchCustomBindings()
        }
      } catch {
        // ignore malformed payloads
      }
      try {
        window.localStorage.removeItem(OAUTH_BIND_STORAGE_KEY)
      } catch {
        // ignore cleanup failure
      }
    }

    window.addEventListener('storage', handleStorage)
    return () => window.removeEventListener('storage', handleStorage)
  }, [onUpdate, fetchCustomBindings])

  // Memoize bindings to prevent unnecessary recalculations
  const bindings: BindingItem[] = useMemo(() => {
    if (!status) return []

    return [
      {
        id: 'email',
        label: t('Email'),
        icon: Mail,
        value: profile.email,
        isBound: Boolean(profile.email),
        isEnabled: true,
        onBind: () => dialogs.open('email'),
      },
      {
        id: 'wechat',
        label: t('WeChat'),
        icon: IconWeChat,
        value: undefined,
        isBound: Boolean(
          (profile as unknown as Record<string, unknown>).wechat_id
        ),
        isEnabled: status?.wechat_login || false,
        onBind: () => dialogs.open('wechat'),
      },
      {
        id: 'github',
        label: t('GitHub'),
        icon: IconGithub,
        value: (profile as unknown as Record<string, unknown>).github_id as
          | string
          | undefined,
        isBound: Boolean(
          (profile as unknown as Record<string, unknown>).github_id
        ),
        isEnabled: status?.github_oauth || false,
        onBind: () => {
          if (status?.github_client_id) {
            handleGitHubOAuth(status.github_client_id)
          }
        },
      },
      {
        id: 'discord',
        label: t('Discord'),
        icon: IconDiscord,
        value: (profile as unknown as Record<string, unknown>).discord_id as
          | string
          | undefined,
        isBound: Boolean(
          (profile as unknown as Record<string, unknown>).discord_id
        ),
        isEnabled: status?.discord_oauth || false,
        onBind: () => {
          if (status?.discord_client_id) {
            handleDiscordOAuth(status.discord_client_id)
          }
        },
      },
      {
        id: 'oidc',
        label: t('OIDC'),
        icon: Shield,
        value: (profile as unknown as Record<string, unknown>).oidc_id as
          | string
          | undefined,
        isBound: Boolean(
          (profile as unknown as Record<string, unknown>).oidc_id
        ),
        isEnabled: status?.oidc_enabled || false,
        onBind: () => {
          if (status?.oidc_authorization_endpoint && status?.oidc_client_id) {
            handleOIDCOAuth(
              status.oidc_authorization_endpoint,
              status.oidc_client_id
            )
          }
        },
      },
      {
        id: 'telegram',
        label: t('Telegram'),
        icon: Send,
        value: (profile as unknown as Record<string, unknown>).telegram_id as
          | string
          | undefined,
        isBound: Boolean(
          (profile as unknown as Record<string, unknown>).telegram_id
        ),
        isEnabled: status?.telegram_oauth || false,
        onBind: () =>
          status?.telegram_oidc
            ? void handleTelegramOAuthBinding()
            : dialogs.open('telegram'),
      },
      {
        id: 'linuxdo',
        label: t('LinuxDO'),
        icon: IconLinuxDo,
        value: (profile as unknown as Record<string, unknown>).linux_do_id as
          | string
          | undefined,
        isBound: Boolean(
          (profile as unknown as Record<string, unknown>).linux_do_id
        ),
        isEnabled: status?.linuxdo_oauth || false,
        onBind: () => {
          if (status?.linuxdo_client_id) {
            handleLinuxDOOAuth(status.linuxdo_client_id)
          }
        },
      },
    ].filter((binding) => binding.isEnabled)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [profile, status, t])

  if (!status) {
    return (
      <SettingsSection title={t('Account Bindings')}>
        {loading ? (
          <Skeleton className='h-32 w-full' />
        ) : (
          <InlineError
            onRetry={() =>
              void queryClient.invalidateQueries({ queryKey: STATUS_QUERY_KEY })
            }
          />
        )}
      </SettingsSection>
    )
  }

  return (
    <>
      <SettingsSection
        title={t('Account Bindings')}
        contentClassName='space-y-5'
      >
        <BindingList>
          {bindings.map((binding) => (
            <BindingRow
              key={binding.id}
              icon={binding.icon}
              label={binding.label}
              bound={binding.isBound}
              value={binding.value}
              action={
                binding.isBound ? (
                  // 除邮箱外，已绑定的内置方式不能在这里更换
                  binding.id === 'email' && (
                    <Button
                      variant='outline'
                      size='sm'
                      onClick={binding.onBind}
                    >
                      {t('Change')}
                    </Button>
                  )
                ) : (
                  <Button variant='outline' size='sm' onClick={binding.onBind}>
                    {t('Bind')}
                  </Button>
                )
              }
            />
          ))}
        </BindingList>

        {/* Custom OAuth Bindings */}
        {customProviders && customProviders.length > 0 && (
          <div className='space-y-3'>
            <h3 className='text-sm font-medium'>{t('Custom OAuth')}</h3>
            {customError && (
              <InlineError
                message={t('Failed to load linked accounts')}
                onRetry={() => void fetchCustomBindings()}
              />
            )}
            {!customBindings && !customError && (
              <Skeleton className='h-14 w-full' />
            )}
            {customBindings && (
              <BindingList>
                {customProviders.map((provider) => {
                  const binding = customBindingsByProviderId.get(provider.id)
                  return (
                    <BindingRow
                      key={provider.id}
                      icon={Link2}
                      label={provider.name}
                      bound={!!binding}
                      value={binding?.provider_user_id}
                      action={
                        binding ? (
                          <Button
                            variant='outline'
                            size='sm'
                            className='text-destructive'
                            onClick={() => setUnbindTarget(binding)}
                          >
                            <Unlink />
                            {t('Unbind')}
                          </Button>
                        ) : (
                          <Button
                            variant='outline'
                            size='sm'
                            onClick={() => handleBindCustomOAuth(provider)}
                          >
                            {t('Bind')}
                          </Button>
                        )
                      }
                    />
                  )
                })}
              </BindingList>
            )}
          </div>
        )}
      </SettingsSection>

      {/* Custom OAuth Unbind Confirmation */}
      <ConfirmDialog
        open={!!unbindTarget}
        onOpenChange={(open) => !open && setUnbindTarget(null)}
        title={t('Confirm Unbind')}
        desc={t(
          'Are you sure you want to unbind {{provider}}? You will no longer be able to log in via this method.',
          {
            provider: unbindTarget?.provider_name || '',
          }
        )}
        confirmText={t('Confirm Unbind')}
        destructive
        handleConfirm={handleUnbindCustom}
        isLoading={unbinding}
      />

      {/* Email Bind Dialog */}
      <EmailBindDialog
        open={dialogs.isOpen('email')}
        onOpenChange={(open) =>
          open ? dialogs.open('email') : dialogs.close('email')
        }
        currentEmail={profile.email}
        onSuccess={onUpdate}
      />

      {/* WeChat Bind Dialog */}
      <WeChatBindDialog
        open={dialogs.isOpen('wechat')}
        onOpenChange={(open) =>
          open ? dialogs.open('wechat') : dialogs.close('wechat')
        }
        qrCodeUrl={status?.wechat_qrcode as string | undefined}
        onSuccess={onUpdate}
      />

      {/* Telegram Bind Dialog */}
      {status?.telegram_bot_name && !status?.telegram_oidc && (
        <TelegramBindDialog
          open={dialogs.isOpen('telegram')}
          onOpenChange={(open) =>
            open ? dialogs.open('telegram') : dialogs.close('telegram')
          }
          botName={status.telegram_bot_name as string}
          onSuccess={onUpdate}
        />
      )}

      <SecureVerificationDialog
        {...verification.dialogProps}
        onOpenChange={(next) => {
          if (!next) {
            pendingBindProof.current?.(null)
            pendingBindProof.current = null
          }
          verification.dialogProps.onOpenChange(next)
        }}
        onCancel={() => {
          pendingBindProof.current?.(null)
          pendingBindProof.current = null
          cancelVerification()
        }}
      />
    </>
  )
}

function BindingList(props: { children: React.ReactNode }) {
  return (
    <ul className='grid gap-3 @3xl/content:grid-cols-2 @7xl/content:grid-cols-3'>
      {props.children}
    </ul>
  )
}

function BindingRow(props: {
  icon: React.ElementType
  label: string
  bound: boolean
  value?: string
  action: React.ReactNode
}) {
  const { t } = useTranslation()
  const Icon = props.icon
  return (
    <li className='flex min-w-0 items-center justify-between gap-3 rounded-md border p-3'>
      <div className='flex min-w-0 items-center gap-3'>
        <Icon className='size-4 shrink-0' aria-hidden='true' />
        <div className='min-w-0'>
          <div className='flex flex-wrap items-center gap-x-2'>
            <p className='min-w-0 text-sm font-medium wrap-anywhere'>
              {props.label}
            </p>
            <StatusBadge
              label={props.bound ? t('Bound') : t('Not bound')}
              variant={props.bound ? 'success' : 'neutral'}
              copyable={false}
            />
          </div>
          {props.bound && props.value && (
            <p className='text-muted-foreground text-xs wrap-anywhere'>
              {props.value}
            </p>
          )}
        </div>
      </div>
      {props.action && <div className='shrink-0'>{props.action}</div>}
    </li>
  )
}
