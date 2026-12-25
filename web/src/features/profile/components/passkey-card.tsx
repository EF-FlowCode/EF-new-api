import { useCallback, useState } from 'react'
import { AlertTriangle, Loader2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { formatRelativeTimestamp, toIntlLocale } from '@/lib/relative-time'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { InlineError } from '@/components/inline-error'
import { StatusBadge } from '@/components/status-badge'
import { usePasskeyManagement } from '@/features/auth/passkey'
import {
  SecureVerificationDialog,
  useSecureVerification,
} from '@/features/auth/secure-verification'
import { SettingsSection } from './settings-section'

export function PasskeyCard() {
  const { t, i18n } = useTranslation()
  const [confirmOpen, setConfirmOpen] = useState(false)
  const { startVerification, dialogProps } = useSecureVerification()

  const {
    status,
    loading,
    registering,
    removing,
    supported,
    enabled,
    lastUsed,
    fetchStatus,
    register,
    remove,
  } = usePasskeyManagement()

  // The server decides which methods each operation accepts: registration
  // also accepts the password (or a recent sign-in) when no factor is enrolled,
  // removal only an enrolled factor.
  const handleRegister = useCallback(async () => {
    if (!supported) {
      toast.info(t('This device does not support Passkey'))
      return
    }
    await startVerification(register, {
      operation: { scope: 'passkey.register' },
      title: t('Security verification'),
      description: t('Confirm your identity before registering a Passkey.'),
    })
  }, [register, startVerification, supported, t])

  const handleRemove = useCallback(async () => {
    setConfirmOpen(false)
    await startVerification(remove, {
      operation: { scope: 'passkey.delete' },
      preferredMethod: '2fa',
      title: t('Security verification'),
      description: t(
        'Confirm your identity before removing this Passkey from your account.'
      ),
    })
  }, [remove, startVerification, t])

  const lastUsedText =
    lastUsed && !Number.isNaN(Date.parse(lastUsed))
      ? formatRelativeTimestamp(
          Date.parse(lastUsed),
          toIntlLocale(i18n.resolvedLanguage || i18n.language)
        )
      : t('Not used yet')

  return (
    <>
      <SettingsSection
        title={t('Passkey')}
        description={t(
          'Use Passkey to sign in without entering your password.'
        )}
        contentClassName='space-y-4'
      >
        {!status && loading && <Skeleton className='h-9 w-full' />}
        {/* 读取失败时 status 为 null，不能当成「未启用」 */}
        {!status && !loading && (
          <InlineError
            message={t('Failed to load Passkey status')}
            onRetry={() => void fetchStatus()}
          />
        )}
        {status && (
          <>
            <div className='flex flex-wrap items-center gap-x-3 gap-y-1'>
              <StatusBadge
                label={enabled ? t('Enabled') : t('Not enabled')}
                variant={enabled ? 'success' : 'neutral'}
                size='lg'
                copyable={false}
              />
              {status.backup_eligible !== undefined && (
                <StatusBadge
                  label={
                    status.backup_eligible
                      ? status.backup_state
                        ? t('Backed up')
                        : t('Not backed up')
                      : t('No backup')
                  }
                  variant={
                    status.backup_eligible
                      ? status.backup_state
                        ? 'success'
                        : 'warning'
                      : 'neutral'
                  }
                  size='lg'
                  copyable={false}
                />
              )}
              {enabled && (
                <span className='text-muted-foreground text-sm'>
                  {t('Last used:')} {lastUsedText}
                </span>
              )}
            </div>
            {enabled ? (
              <Button
                variant='outline'
                className='text-destructive'
                disabled={removing}
                onClick={() => setConfirmOpen(true)}
              >
                {removing ? (
                  <Loader2 className='animate-spin' />
                ) : (
                  <AlertTriangle />
                )}
                {t('Remove Passkey')}
              </Button>
            ) : (
              <Button
                onClick={handleRegister}
                disabled={!supported || registering}
              >
                {registering && <Loader2 className='animate-spin' />}
                {t('Enable Passkey')}
              </Button>
            )}
            {!enabled && !supported && (
              <p className='text-muted-foreground text-sm'>
                {t(
                  'Use a compatible browser or device with biometric authentication or a security key to register a Passkey.'
                )}
              </p>
            )}
          </>
        )}
      </SettingsSection>

      <ConfirmDialog
        open={confirmOpen}
        onOpenChange={setConfirmOpen}
        title={t('Remove Passkey?')}
        desc={t(
          'Removing Passkey will require you to sign in with your password next time. You can re-register anytime.'
        )}
        confirmText={t('Remove')}
        destructive
        isLoading={removing}
        handleConfirm={() => void handleRemove()}
      />
      <SecureVerificationDialog {...dialogProps} />
    </>
  )
}
