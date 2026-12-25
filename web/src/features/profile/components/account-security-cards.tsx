import { useState } from 'react'
import { Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Button } from '@/components/ui/button'
import { ChangePasswordDialog } from './dialogs/change-password-dialog'
import { DeleteAccountDialog } from './dialogs/delete-account-dialog'
import { SettingsSection } from './settings-section'

export function PasswordCard({ username }: { username: string }) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)

  return (
    <>
      <SettingsSection
        title={t('Password')}
        description={t('Changing it signs out your other devices.')}
      >
        <Button variant='outline' onClick={() => setOpen(true)}>
          {t('Change Password')}
        </Button>
      </SettingsSection>
      <ChangePasswordDialog
        open={open}
        onOpenChange={setOpen}
        username={username}
      />
    </>
  )
}

export function DeleteAccountCard({ username }: { username: string }) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)

  return (
    <>
      <SettingsSection
        title={t('Delete Account')}
        description={t('Permanently delete your account and all data')}
      >
        <Button
          variant='outline'
          className='text-destructive'
          onClick={() => setOpen(true)}
        >
          <Trash2 />
          {t('Delete Account')}
        </Button>
      </SettingsSection>
      <DeleteAccountDialog
        open={open}
        onOpenChange={setOpen}
        username={username}
      />
    </>
  )
}
