import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { getRequestErrorMessage } from '@/lib/api'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { deleteInvitationCode } from '../api'
import type { InvitationCode } from '../types'

type InvitationCodeDeleteDialogProps = {
  open: boolean
  /** 待删除的邀请码 */
  record: InvitationCode | null
  onClose: () => void
  onDeleted: () => void
}

export function InvitationCodeDeleteDialog({
  open,
  record,
  onClose,
  onDeleted,
}: InvitationCodeDeleteDialogProps) {
  const { t } = useTranslation()
  const [isDeleting, setIsDeleting] = useState(false)

  const handleDelete = async () => {
    if (!record) return
    setIsDeleting(true)
    try {
      await deleteInvitationCode(record.id)
      toast.success(t('Deleted'))
      onDeleted()
    } catch (error) {
      toast.error(getRequestErrorMessage(error, t('Delete failed')))
    } finally {
      setIsDeleting(false)
      onClose()
    }
  }

  return (
    <ConfirmDialog
      open={open}
      onOpenChange={(nextOpen) => {
        if (!nextOpen && !isDeleting) onClose()
      }}
      title={t('Delete this invitation code?')}
      desc={t('This action cannot be undone.')}
      confirmText={t('Delete')}
      destructive
      isLoading={isDeleting}
      handleConfirm={() => void handleDelete()}
    />
  )
}
