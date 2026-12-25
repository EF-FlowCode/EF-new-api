import { Loader2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { formatCreditedQuota } from '../../lib/amount'
import { formatCreemPrice } from '../../lib/format'
import type { CreemProduct } from '../../types'

interface CreemConfirmDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  onConfirm: () => void
  product: CreemProduct | null
  processing: boolean
}

export function CreemConfirmDialog({
  open,
  onOpenChange,
  onConfirm,
  product,
  processing,
}: CreemConfirmDialogProps) {
  const { t } = useTranslation()

  if (!product) return null

  const rows = [
    { label: t('Product'), value: product.name },
    {
      label: t('Amount credited'),
      value: formatCreditedQuota(product.quota, t),
    },
    {
      label: t('Actual Amount'),
      value: formatCreemPrice(product.price, product.currency),
    },
  ]

  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        if (!processing) onOpenChange(next)
      }}
    >
      <DialogContent className='sm:max-w-md'>
        <DialogHeader>
          <DialogTitle>{t('Confirm Creem Purchase')}</DialogTitle>
          <DialogDescription>
            {t('The payment page opens in a new tab.')}
          </DialogDescription>
        </DialogHeader>

        <dl className='divide-y rounded-md border text-sm'>
          {rows.map((row) => (
            <div
              key={row.label}
              className='flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1 px-4 py-3'
            >
              <dt className='text-muted-foreground'>{row.label}</dt>
              <dd className='min-w-0 text-base font-semibold break-words tabular-nums'>
                {row.value}
              </dd>
            </div>
          ))}
        </dl>

        <DialogFooter>
          <Button
            variant='outline'
            onClick={() => onOpenChange(false)}
            disabled={processing}
          >
            {t('Cancel')}
          </Button>
          <Button onClick={onConfirm} disabled={processing}>
            {processing && <Loader2 className='animate-spin' />}
            {processing ? t('Processing...') : t('Confirm Payment')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
