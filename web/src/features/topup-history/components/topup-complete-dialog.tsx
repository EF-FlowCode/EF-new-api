import { useTranslation } from 'react-i18next'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { formatPaymentAmount, formatTopupQuota } from '../lib'
import type { TopupRecord } from '../types'

type TopupCompleteDialogProps = {
  /** 待补单的订单；null 时不显示 */
  order: TopupRecord | null
  isLoading: boolean
  onConfirm: (tradeNo: string) => void
  onCancel: () => void
}

export function TopupCompleteDialog({
  order,
  isLoading,
  onConfirm,
  onCancel,
}: TopupCompleteDialogProps) {
  const { t } = useTranslation()
  return (
    <ConfirmDialog
      open={order !== null}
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
        if (order && !isLoading) onConfirm(order.trade_no)
      }}
    >
      {order && (
        <dl className='bg-muted/50 grid grid-cols-[auto_1fr] gap-x-4 gap-y-2 rounded-lg border p-4 text-sm tabular-nums'>
          <dt className='text-muted-foreground'>{t('Trade no.')}</dt>
          <dd className='text-end font-mono break-all'>{order.trade_no}</dd>
          <dt className='text-muted-foreground'>{t('User ID')}</dt>
          <dd className='text-end'>#{order.user_id}</dd>
          <dt className='text-muted-foreground'>{t('Payment amount')}</dt>
          <dd className='text-end font-semibold'>
            {formatPaymentAmount(order.money)}
          </dd>
          <dt className='text-muted-foreground'>{t('Top-up quota')}</dt>
          <dd className='text-end'>{formatTopupQuota(order)}</dd>
        </dl>
      )}
    </ConfirmDialog>
  )
}
