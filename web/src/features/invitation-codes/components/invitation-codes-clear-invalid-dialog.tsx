import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { getRequestErrorMessage } from '@/lib/api'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { deleteInvalidInvitationCodes } from '../api'

type InvitationCodesClearInvalidDialogProps = {
  open: boolean
  onClose: () => void
  onCleared: () => void
}

/** 「清理失效码」确认：一次删掉所有已禁用 / 已过期 / 已用完的邀请码 */
export function InvitationCodesClearInvalidDialog({
  open,
  onClose,
  onCleared,
}: InvitationCodesClearInvalidDialogProps) {
  const { t } = useTranslation()
  const [isClearing, setIsClearing] = useState(false)

  const handleClear = async () => {
    setIsClearing(true)
    try {
      const count = await deleteInvalidInvitationCodes()
      toast.success(t('Deleted {{count}} invalid codes', { count }))
      onCleared()
    } catch (error) {
      toast.error(getRequestErrorMessage(error, t('Operation failed')))
    } finally {
      setIsClearing(false)
      onClose()
    }
  }

  return (
    <ConfirmDialog
      open={open}
      onOpenChange={(nextOpen) => {
        if (!nextOpen && !isClearing) onClose()
      }}
      title={t('Clear all invalid invitation codes?')}
      desc={t(
        'This will delete codes that are disabled, expired, or exhausted. The action cannot be undone.'
      )}
      confirmText={t('Clear')}
      destructive
      isLoading={isClearing}
      handleConfirm={() => void handleClear()}
    />
  )
}
