import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { useSystemConfigStore } from '@/stores/system-config-store'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { ConfirmDialog } from '@/components/confirm-dialog'
import {
  buildModelPriceChanges,
  parseOptions,
  type PricingOptionMaps,
} from './price-change-review'
import {
  defaultSample,
  loadPreview,
  prepareSync,
  previewRule,
  priceDelta,
  priceOptions,
  validSample,
  type PreviewResult,
} from './price-preview'
import type {
  PricingOptionRecords,
  ResolutionsMap,
} from './upstream-ratio-sync-helpers'

type Props = {
  onOpenChange: (open: boolean) => void
  isSaving: boolean
} & (
  | {
      sync?: never
      saved: PricingOptionMaps
      draft: PricingOptionMaps
      onConfirm: (names: string[]) => void
    }
  | {
      sync: { current: PricingOptionRecords; source: ResolutionsMap }
      onConfirm: (selection: ResolutionsMap) => void
    }
)

const amount = (v: number) => Number(v.toPrecision(9)).toString()

export function PriceChangeReviewDialog(props: Props) {
  const { t } = useTranslation()
  const currency = useSystemConfigStore((s) => s.config.currency)
  const custom = currency.quotaDisplayType === 'CUSTOM'
  const unit = custom
    ? currency.customCurrencySymbol
    : currency.quotaDisplayType === 'CNY'
      ? 'CNY'
      : 'USD'
  const rate = custom
    ? currency.customCurrencyExchangeRate
    : unit === 'CNY'
      ? currency.usdExchangeRate
      : 1
  const [convert, setConvert] = useState(false)
  const [sample, setSample] = useState(defaultSample)
  const [overrides, setOverrides] = useState<Set<string>>(new Set())
  const converted = convert && unit !== 'USD'
  const validRate = Number.isFinite(rate) && rate > 0
  const sync = props.sync
  const plan =
    sync && prepareSync(sync.current, sync.source, converted ? rate : 1)
  const before = props.sync ? priceOptions(props.sync.current) : props.saved
  const after = props.sync ? priceOptions(plan!.next) : props.draft
  const changes = buildModelPriceChanges(before, after)
  const a = parseOptions(before)
  const b = parseOptions(after)
  const rules = changes.flatMap(({ model }) => [
    previewRule(a, model),
    previewRule(b, model),
  ])
  const preview = useQuery({
    queryKey: ['price-preview', sample, rules],
    queryFn: ({ signal }) => loadPreview(sample, rules, signal),
    enabled: validSample(sample) && rules.length > 0,
    gcTime: 0,
    retry: false,
    refetchOnWindowFocus: false,
  })
  const money = (quote?: PreviewResult) => {
    if (quote?.amount == null) return '—'
    const local =
      validRate && unit !== 'USD'
        ? ` · ${unit} ${amount(quote.amount * rate)}`
        : ''
    return `USD ${amount(quote.amount)}${local}${quote.tier ? ' · ' + quote.tier : ''}`
  }
  const invalidText = t(
    'Invalid or incomplete price. The current price will be kept.'
  )
  const rows = changes.map((change, i) => {
    const previous = preview.data?.[2 * i]
    const next = preview.data?.[2 * i + 1]
    const needsApproval = plan?.protectedModels.has(change.model)
    const reason =
      next?.reason === 'context'
        ? t('This rule needs request or plugin data.')
        : next?.reason === 'invalid' || (sync && next?.reason === 'missing')
          ? invalidText
          : ''
    const skip = !!reason && (!!sync || next?.reason !== 'context')
    return { change, previous, next, reason, skip, needsApproval }
  })
  const selected = rows
    .filter(
      (row) =>
        !row.skip && (!row.needsApproval || overrides.has(row.change.model))
    )
    .map((row) => row.change.model)
  const ready =
    validSample(sample) &&
    preview.isSuccess &&
    !preview.isFetching &&
    selected.length > 0 &&
    (!converted || validRate)
  const confirm = () => {
    if (!ready) return
    if (props.sync) {
      props.onConfirm(
        Object.fromEntries(selected.map((name) => [name, plan!.selected[name]]))
      )
    } else props.onConfirm(selected)
  }
  const display = (label: string, value: string | null) =>
    value === null ? t('Not Set') : label === 'Billing Mode' ? t(value) : value
  const fields = [
    ['input', t('Input tokens')],
    ['output', t('Output tokens')],
    ['cached', t('Cached input')],
  ] as const
  return (
    <ConfirmDialog
      open
      onOpenChange={props.onOpenChange}
      title={t('Review price changes')}
      desc={t(
        'After saving, {{count}} models are billed at the new prices. Check each change before confirming.',
        { count: selected.length }
      )}
      className='max-h-[90dvh] overflow-y-auto sm:max-w-3xl'
      isLoading={props.isSaving}
      disabled={!ready}
      handleConfirm={confirm}
      confirmText={t('Confirm and save')}
    >
      <div className='space-y-2 text-sm'>
        <p>
          {t(
            'Sample cost before group multipliers. Cached tokens are included in the input.'
          )}
        </p>
        <div className='grid grid-cols-3 gap-2'>
          {fields.map(([key, label]) => (
            <label key={key} className='text-xs'>
              {label}
              <Input
                type='number'
                min={0}
                max={1000000000}
                step={1}
                disabled={props.isSaving}
                value={Number.isNaN(sample[key]) ? '' : sample[key]}
                onChange={(e) =>
                  setSample({ ...sample, [key]: e.target.valueAsNumber })
                }
              />
            </label>
          ))}
        </div>
        {!validSample(sample) && (
          <p role='alert'>
            {t(
              'Use whole token counts. Cached input cannot exceed total input.'
            )}
          </p>
        )}
        {unit !== 'USD' &&
          (validRate ? (
            <div className='flex flex-wrap items-center gap-3'>
              <span>
                1 USD = {rate} {unit}
              </span>
              {sync && (
                <label className='flex items-center gap-2'>
                  <Checkbox
                    checked={convert}
                    disabled={props.isSaving}
                    onCheckedChange={(v) => {
                      setConvert(v === true)
                      setOverrides(new Set())
                    }}
                  />
                  {t(
                    'Treat source prices as {{unit}} and convert to USD once.',
                    { unit }
                  )}
                </label>
              )}
            </div>
          ) : (
            <p role='alert'>{t('Exchange rate must be greater than 0')}</p>
          ))}
        {preview.isFetching && <p role='status'>{t('Loading...')}</p>}
        {preview.isError && (
          <Button variant='outline' onClick={() => void preview.refetch()}>
            {t('Retry')}
          </Button>
        )}
      </div>
      <ul
        aria-label={t('Review price changes')}
        className='flex max-h-[45vh] flex-col gap-3 overflow-y-auto pr-1 text-sm'
      >
        {plan?.invalid.map((model) => (
          <li key={model} className='text-destructive break-all'>
            {model} · {invalidText}
          </li>
        ))}
        {!changes.length && !plan?.invalid.length && <li>{t('No changes')}</li>}
        {rows.map(({ change, previous, next, reason, skip, needsApproval }) => (
          <li key={change.model} className='space-y-2 rounded-md border p-3'>
            <p className='font-mono font-medium break-all'>{change.model}</p>
            {reason && (
              <p className='text-destructive'>
                {skip && t('Skipped')} {reason}
              </p>
            )}
            {needsApproval && !skip && (
              <label className='flex items-center gap-2 font-medium'>
                <Checkbox
                  disabled={props.isSaving}
                  checked={overrides.has(change.model)}
                  onCheckedChange={(v) =>
                    setOverrides((old) => {
                      const updated = new Set(old)
                      if (v === true) updated.add(change.model)
                      else updated.delete(change.model)
                      return updated
                    })
                  }
                />
                {t('Replace the existing price for this model')}
              </label>
            )}
            <p className='font-mono text-xs break-all'>
              {money(previous)} → {money(next)} (
              {priceDelta(previous?.amount, next?.amount)})
            </p>
            {sync && (
              <p className='text-muted-foreground text-xs break-all'>
                {t('Source quote')} · {converted ? unit : 'USD'} ·{' '}
                {JSON.stringify(sync.source[change.model])}
              </p>
            )}
            <dl className='grid gap-1.5'>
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
