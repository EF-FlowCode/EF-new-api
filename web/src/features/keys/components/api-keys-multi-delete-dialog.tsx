import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { batchDeleteApiKeys } from '../api'
import { ERROR_MESSAGES } from '../constants'
import { type ApiKey } from '../types'
import { useApiKeys } from './api-keys-provider'

type ApiKeysMultiDeleteDialogProps = {
  targets: readonly Pick<ApiKey, 'id' | 'name'>[]
  onOpenChange: (open: boolean) => void
  onDeleted: () => void
}

export function ApiKeysMultiDeleteDialog({
  targets,
  onOpenChange,
  onDeleted,
}: ApiKeysMultiDeleteDialogProps) {
  const { t } = useTranslation()
  const { triggerRefresh } = useApiKeys()
  const [isDeleting, setIsDeleting] = useState(false)

  const handleConfirm = async () => {
    if (isDeleting || targets.length === 0) return
    setIsDeleting(true)
    try {
      const ids = targets.map((target) => target.id)
      const result = await batchDeleteApiKeys(ids)

      if (result.success) {
        const count = result.data ?? ids.length
        toast.success(t('Successfully deleted {{count}} API key(s)', { count }))
        onDeleted()
        triggerRefresh()
        onOpenChange(false)
      } else {
        toast.error(result.message || t(ERROR_MESSAGES.BATCH_DELETE_FAILED))
      }
    } catch (_error) {
      toast.error(t(ERROR_MESSAGES.UNEXPECTED))
    } finally {
      setIsDeleting(false)
    }
  }

  return (
    <ConfirmDialog
      destructive
      open
      onOpenChange={(open) => {
        // Keep the frozen targets on screen until the request settles.
        if (!open && isDeleting) return
        onOpenChange(open)
      }}
      handleConfirm={handleConfirm}
      isLoading={isDeleting}
      disabled={targets.length === 0}
      className='max-w-md'
      title={t('Delete {{count}} API key(s)?', { count: targets.length })}
      desc={
        <>
          {t('You are about to delete {{count}} API key(s).', {
            count: targets.length,
          })}{' '}
          <br />
          {t('This action cannot be undone.')}
        </>
      }
      confirmText={t('Delete')}
    >
      <div className='flex flex-col gap-2'>
        <p className='text-sm font-medium'>{t('API keys to delete')}</p>
        <ul className='max-h-60 overflow-y-auto rounded-md border text-sm'>
          {targets.map((target) => (
            <li
              key={target.id}
              className='flex flex-col gap-1 border-b px-3 py-2 last:border-b-0'
            >
              <span className='break-all'>{target.name}</span>
              <span className='text-muted-foreground'>ID: {target.id}</span>
            </li>
          ))}
        </ul>
      </div>
    </ConfirmDialog>
  )
}
