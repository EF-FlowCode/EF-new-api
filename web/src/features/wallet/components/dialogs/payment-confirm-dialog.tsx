import { Loader2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { DEFAULT_DISCOUNT_RATE } from '../../constants'
import { formatCurrency, getPaymentIcon } from '../../lib'
import { formatCreditedQuota, getCreditedQuota } from '../../lib/amount'
import type { PaymentMethod } from '../../types'

interface PaymentConfirmDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  onConfirm: () => void
  topupAmount: number
  paymentAmount: number
  paymentMethod: PaymentMethod | undefined
  calculating: boolean
  processing: boolean
  discountRate?: number
}

export function PaymentConfirmDialog({
  open,
  onOpenChange,
  onConfirm,
  topupAmount,
  paymentAmount,
  paymentMethod,
  calculating,
  processing,
  discountRate = DEFAULT_DISCOUNT_RATE,
}: PaymentConfirmDialogProps) {
  const { t } = useTranslation()
  const hasAmount = paymentAmount > 0
  const hasDiscount = discountRate > 0 && discountRate < 1 && hasAmount
  const originalAmount = hasDiscount ? paymentAmount / discountRate : 0
  const discountAmount = hasDiscount ? originalAmount - paymentAmount : 0

  return (
    <AlertDialog
      open={open}
      onOpenChange={(next) => {
        // 下单请求处理中不能关闭，避免看不到结果
        if (!processing) onOpenChange(next)
      }}
    >
      <AlertDialogContent className='sm:max-w-md'>
        <AlertDialogHeader>
          <AlertDialogTitle>{t('Confirm Payment')}</AlertDialogTitle>
          <AlertDialogDescription>
            {t('The payment page opens in a new tab.')}
          </AlertDialogDescription>
        </AlertDialogHeader>

        <dl className='divide-y rounded-md border text-sm'>
          <div className='flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1 px-4 py-3'>
            <dt className='text-muted-foreground'>{t('Amount credited')}</dt>
            <dd className='text-base font-semibold break-words tabular-nums'>
              {formatCreditedQuota(getCreditedQuota(topupAmount), t)}
            </dd>
          </div>
          <div className='flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1 px-4 py-3'>
            <dt className='text-muted-foreground'>{t('Actual Amount')}</dt>
            <dd className='flex flex-wrap items-baseline gap-x-2 tabular-nums'>
              {calculating ? (
                <Skeleton className='h-6 w-24' />
              ) : (
                <>
                  {hasDiscount && (
                    <s className='text-muted-foreground'>
                      {formatCurrency(originalAmount)}
                    </s>
                  )}
                  <span className='text-xl font-semibold'>
                    {hasAmount ? formatCurrency(paymentAmount) : '—'}
                  </span>
                </>
              )}
            </dd>
          </div>
          {hasDiscount && !calculating && (
            <div className='flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1 px-4 py-3'>
              <dt className='text-muted-foreground'>{t('You save')}</dt>
              <dd className='text-primary font-medium tabular-nums'>
                {formatCurrency(discountAmount)}
              </dd>
            </div>
          )}
          <div className='flex flex-wrap items-center justify-between gap-x-4 gap-y-1 px-4 py-3'>
            <dt className='text-muted-foreground'>{t('Payment Method')}</dt>
            <dd className='flex min-w-0 items-center gap-2 font-medium'>
              {getPaymentIcon(
                paymentMethod?.type,
                'h-4 w-4 shrink-0',
                paymentMethod?.icon,
                paymentMethod?.name
              )}
              <span className='min-w-0 break-words'>{paymentMethod?.name}</span>
            </dd>
          </div>
        </dl>

        {!hasAmount && !calculating && (
          <p role='alert' className='text-destructive text-sm'>
            {t(
              'The amount could not be calculated. Check it on the payment page before paying.'
            )}
          </p>
        )}

        <AlertDialogFooter>
          <AlertDialogCancel disabled={processing}>
            {t('Cancel')}
          </AlertDialogCancel>
          <Button onClick={onConfirm} disabled={processing}>
            {processing && <Loader2 className='animate-spin' />}
            {processing ? t('Processing...') : t('Confirm Payment')}
          </Button>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}
