import { useTranslation } from 'react-i18next'
import { ConfirmDialog } from '@/components/confirm-dialog'
import type { ModelPriceChange } from './price-change-review'

type PriceChangeReviewDialogProps = {
  open: boolean
  onOpenChange: (open: boolean) => void
  changes: ModelPriceChange[]
  isSaving: boolean
  onConfirm: () => void
}

/** Lists every model whose price changes so the save is confirmed knowingly. */
export function PriceChangeReviewDialog(props: PriceChangeReviewDialogProps) {
  const { t } = useTranslation()
  const display = (label: string, value: string | null) => {
    if (value === null) return t('Not Set')
    return label === 'Billing Mode' ? t(value) : value
  }

  return (
    <ConfirmDialog
      open={props.open}
      onOpenChange={props.onOpenChange}
      title={t('Review price changes')}
      desc={t(
        'After saving, {{count}} models are billed at the new prices. Check each change before confirming.',
        { count: props.changes.length }
      )}
      className='sm:max-w-2xl'
      isLoading={props.isSaving}
      handleConfirm={props.onConfirm}
      confirmText={t('Save changes')}
    >
      <ul
        aria-label={t('Review price changes')}
        className='flex max-h-[50vh] flex-col gap-3 overflow-y-auto pr-1 text-sm'
      >
        {props.changes.map((change) => (
          <li key={change.model} className='rounded-md border p-3'>
            <p className='font-mono font-medium break-all'>{change.model}</p>
            <dl className='mt-2 grid gap-1.5'>
              {change.lines.map((line) => (
                <div
                  key={line.label}
                  className='grid gap-1 sm:grid-cols-[10rem_minmax(0,1fr)]'
                >
                  <dt className='text-muted-foreground'>{t(line.label)}</dt>
                  <dd className='min-w-0 font-mono text-xs break-all whitespace-pre-wrap'>
                    <span className='text-muted-foreground line-through'>
                      {display(line.label, line.before)}
                    </span>
                    <span> → </span>
                    <span className='font-medium'>
                      {display(line.label, line.after)}
                    </span>
                  </dd>
                </div>
              ))}
            </dl>
          </li>
        ))}
      </ul>
    </ConfirmDialog>
  )
}
