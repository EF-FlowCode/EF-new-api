import { useState } from 'react'
import { Loader2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { isAccountPasswordLengthValid } from '@/lib/password-policy'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Label } from '@/components/ui/label'
import { PasswordInput } from '@/components/password-input'
import {
  PasswordConfirmationStatus,
  PasswordStrength,
} from '@/components/password-strength'
import {
  SecureVerificationDialog,
  useSecureVerification,
  type SecurityProof,
} from '@/features/auth/secure-verification'
import { updateUserProfile } from '../../api'

// ============================================================================
// Change Password Dialog Component
// ============================================================================

interface ChangePasswordDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  username: string
}

export function ChangePasswordDialog({
  open,
  onOpenChange,
  username,
}: ChangePasswordDialogProps) {
  const { t } = useTranslation()
  const [loading, setLoading] = useState(false)
  const [formData, setFormData] = useState({
    originalPassword: '',
    newPassword: '',
    confirmPassword: '',
  })

  const handleChange = (field: string, value: string) => {
    setFormData((prev) => ({ ...prev, [field]: value }))
  }

  const verification = useSecureVerification()

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()

    // Validation
    if (!formData.originalPassword) {
      toast.error(t('Please enter your current password'))
      return
    }

    if (!formData.newPassword) {
      toast.error(t('Please enter a new password'))
      return
    }

    if (!isAccountPasswordLengthValid(formData.newPassword)) {
      toast.error(t('Password must be between 8 and 20 characters'))
      return
    }

    if (formData.originalPassword === formData.newPassword) {
      toast.error(t('New password must be different from current password'))
      return
    }

    if (formData.newPassword !== formData.confirmPassword) {
      toast.error(t('Passwords do not match'))
      return
    }

    const submit = async (proof?: SecurityProof) => {
      const response = await updateUserProfile(
        {
          original_password: formData.originalPassword,
          password: formData.newPassword,
        },
        proof?.proof_token
      )

      if (response.success) {
        toast.success(t('Password changed successfully'))
        onOpenChange(false)
        setFormData({
          originalPassword: '',
          newPassword: '',
          confirmPassword: '',
        })
      } else {
        toast.error(response.message || t('Failed to change password'))
      }
    }

    try {
      setLoading(true)
      await verification.startVerification(submit, {
        operation: { scope: 'account.password.change' },
        description: t('Confirm your identity before changing your password.'),
      })
    } catch (_error) {
      toast.error(t('Failed to change password'))
    } finally {
      setLoading(false)
    }
  }

  const handleOpenChange = (next: boolean) => {
    if (loading) return
    // 取消或关闭后不保留已填的密码
    if (!next) {
      setFormData({
        originalPassword: '',
        newPassword: '',
        confirmPassword: '',
      })
    }
    onOpenChange(next)
  }

  return (
    <Dialog open={open} onOpenChange={handleOpenChange}>
      <DialogContent className='sm:max-w-md'>
        <form onSubmit={handleSubmit}>
          <DialogHeader>
            <DialogTitle>{t('Change Password')}</DialogTitle>
            <DialogDescription>
              {t('Update your password for account:')}{' '}
              <strong className='wrap-anywhere'>{username}</strong>
            </DialogDescription>
          </DialogHeader>

          <div className='my-6 space-y-4'>
            <div className='space-y-2'>
              <Label htmlFor='currentPassword'>{t('Current Password')}</Label>
              <PasswordInput
                id='currentPassword'
                value={formData.originalPassword}
                onChange={(e) =>
                  handleChange('originalPassword', e.target.value)
                }
                disabled={loading}
                required
                autoComplete='current-password'
              />
            </div>

            <div className='space-y-2'>
              <Label htmlFor='newPassword'>{t('New Password')}</Label>
              <PasswordInput
                id='newPassword'
                value={formData.newPassword}
                onChange={(e) => handleChange('newPassword', e.target.value)}
                disabled={loading}
                required
                autoComplete='new-password'
                aria-describedby='change-password-strength'
              />
              <PasswordStrength
                id='change-password-strength'
                value={formData.newPassword}
              />
            </div>

            <div className='space-y-2'>
              <Label htmlFor='confirmPassword'>
                {t('Confirm New Password')}
              </Label>
              <PasswordInput
                id='confirmPassword'
                value={formData.confirmPassword}
                onChange={(e) =>
                  handleChange('confirmPassword', e.target.value)
                }
                disabled={loading}
                required
                autoComplete='new-password'
                aria-describedby='change-password-confirmation-status'
              />
              <PasswordConfirmationStatus
                id='change-password-confirmation-status'
                password={formData.newPassword}
                confirmation={formData.confirmPassword}
              />
            </div>
          </div>

          <DialogFooter>
            <Button
              type='button'
              variant='outline'
              onClick={() => handleOpenChange(false)}
              disabled={loading}
            >
              {t('Cancel')}
            </Button>
            <Button type='submit' disabled={loading}>
              {loading && <Loader2 className='mr-2 h-4 w-4 animate-spin' />}
              {loading ? t('Changing...') : t('Change Password')}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
      <SecureVerificationDialog {...verification.dialogProps} />
    </Dialog>
  )
}
