import { useTranslation } from 'react-i18next'
import { ConfirmDialog } from '@/components/confirm-dialog'

type TopupCompleteDialogProps = {
  /** 待补单的订单号；null 时不显示 */
  tradeNo: string | null
  isLoading: boolean
  onConfirm: (tradeNo: string) => void
  onCancel: () => void
}

export function TopupCompleteDialog({
  tradeNo,
  isLoading,
  onConfirm,
  onCancel,
}: TopupCompleteDialogProps) {
  const { t } = useTranslation()
  return (
    <ConfirmDialog
      open={tradeNo !== null}
      onOpenChange={(open) => {
        if (!open && !isLoading) onCancel()
      }}
      title={t('Complete the order?')}
      desc={t(
        'This will mark the order as success and credit the quota to the user.'
      )}
      confirmText={t('Confirm')}
      isLoading={isLoading}
      handleConfirm={() => {
        if (tradeNo) onConfirm(tradeNo)
      }}
    />
  )
}
