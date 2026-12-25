import { AlertTriangle, RefreshCw } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { useDialogs } from '@/hooks/use-dialog'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { InlineError } from '@/components/inline-error'
import { StatusBadge } from '@/components/status-badge'
import { useTwoFA } from '../hooks'
import { TwoFABackupDialog } from './dialogs/two-fa-backup-dialog'
import { TwoFADisableDialog } from './dialogs/two-fa-disable-dialog'
import { TwoFASetupDialog } from './dialogs/two-fa-setup-dialog'
import { SettingsSection } from './settings-section'

type DialogKey = 'setup' | 'disable' | 'backup'

export function TwoFACard() {
  const { t } = useTranslation()
  const { status, loading, refetch } = useTwoFA()
  const dialogs = useDialogs<DialogKey>()

  return (
    <>
      <SettingsSection
        title={t('Two-Factor Authentication')}
        description={t('Add an extra layer of security to your account')}
        contentClassName='space-y-4'
      >
        {!status && loading && <Skeleton className='h-9 w-full' />}
        {!status && !loading && (
          <InlineError
            message={t('Failed to load two-factor authentication status')}
            onRetry={() => void refetch()}
          />
        )}
        {status && (
          <>
            <div className='flex flex-wrap items-center gap-x-3 gap-y-1'>
              <StatusBadge
                label={status.enabled ? t('Enabled') : t('Not enabled')}
                variant={status.enabled ? 'success' : 'neutral'}
                size='lg'
                copyable={false}
              />
              {status.locked && (
                <StatusBadge
                  label={t('Locked')}
                  variant='danger'
                  size='lg'
                  copyable={false}
                />
              )}
              {status.enabled && (
                <span className='text-muted-foreground text-sm'>
                  {t('Backup codes remaining: {{count}}', {
                    count: status.backup_codes_remaining,
                  })}
                </span>
              )}
            </div>
            {status.enabled ? (
              <div className='flex flex-wrap gap-2'>
                <Button
                  variant='outline'
                  onClick={() => dialogs.open('backup')}
                >
                  <RefreshCw />
                  {t('Regenerate Backup Codes')}
                </Button>
                <Button
                  variant='outline'
                  className='text-destructive'
                  onClick={() => dialogs.open('disable')}
                >
                  <AlertTriangle />
                  {t('Disable 2FA')}
                </Button>
              </div>
            ) : (
              <Button onClick={() => dialogs.open('setup')}>
                {t('Enable 2FA')}
              </Button>
            )}
          </>
        )}
      </SettingsSection>

      <TwoFASetupDialog
        open={dialogs.isOpen('setup')}
        onOpenChange={(open) =>
          open ? dialogs.open('setup') : dialogs.close('setup')
        }
        onSuccess={refetch}
      />
      <TwoFADisableDialog
        open={dialogs.isOpen('disable')}
        onOpenChange={(open) =>
          open ? dialogs.open('disable') : dialogs.close('disable')
        }
        onSuccess={refetch}
      />
      <TwoFABackupDialog
        open={dialogs.isOpen('backup')}
        onOpenChange={(open) =>
          open ? dialogs.open('backup') : dialogs.close('backup')
        }
        onSuccess={refetch}
      />
    </>
  )
}
