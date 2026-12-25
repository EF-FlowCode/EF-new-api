import { useState, type ReactNode } from 'react'
import { Loader2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { useSystemConfigStore } from '@/stores/system-config-store'
import { cn } from '@/lib/utils'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import {
  InputGroup,
  InputGroupAddon,
  InputGroupInput,
  InputGroupText,
} from '@/components/ui/input-group'
import { Skeleton } from '@/components/ui/skeleton'
import { InlineError } from '@/components/inline-error'
import { SettingsSection } from '@/features/profile/components/settings-section'
import {
  calculatePresetPricing,
  formatCurrency,
  getDiscountLabel,
  getMinTopupAmount,
  getPaymentIcon,
} from '../lib'
import {
  formatCreditedQuota,
  formatTopupAmount,
  getCreditedQuota,
  getPricingAmount,
  getTopupUnitSymbol,
} from '../lib/amount'
import type {
  CreemProduct,
  PaymentMethod,
  PresetAmount,
  TopupInfo,
  WaffoPayMethod,
} from '../types'
import { CreemProductsSection } from './creem-products-section'

interface RechargeFormCardProps {
  topupInfo: TopupInfo | null
  loading: boolean
  error: boolean
  onRetry: () => void
  presetAmounts: PresetAmount[]
  selectedPreset: number | null
  onSelectPreset: (preset: PresetAmount) => void
  topupAmount: number
  onTopupAmountChange: (amount: number) => void
  paymentAmount: number
  calculating: boolean
  onPaymentMethodSelect: (method: PaymentMethod) => void
  paymentLoading: string | null
  priceRatio: number
  onCreemProductSelect: (product: CreemProduct) => void
  onWaffoMethodSelect: (method: WaffoPayMethod, index: number) => void
}

export function RechargeFormCard(props: RechargeFormCardProps) {
  const { t } = useTranslation()
  const { topupInfo } = props

  let body: ReactNode
  if (topupInfo) {
    body = <RechargeSteps {...props} topupInfo={topupInfo} />
  } else if (props.loading) {
    body = <RechargeSkeleton />
  } else {
    body = (
      <InlineError
        message={t('Failed to load top-up options')}
        onRetry={props.onRetry}
      />
    )
  }

  return <SettingsSection title={t('Recharge')}>{body}</SettingsSection>
}

function RechargeSkeleton() {
  return (
    <div className='space-y-5'>
      <div className='grid grid-cols-[repeat(auto-fill,minmax(min(100%,8.5rem),1fr))] gap-2 sm:gap-3'>
        {Array.from({ length: 8 }, (_, i) => (
          <Skeleton key={i} className='h-18' />
        ))}
      </div>
      <Skeleton className='h-9 w-full' />
      <Skeleton className='h-20 w-full' />
    </div>
  )
}

function RechargeSteps(
  props: RechargeFormCardProps & { topupInfo: TopupInfo }
) {
  const { t } = useTranslation()
  // 货币设置变化时重新渲染金额
  useSystemConfigStore((state) => state.config.currency)
  const [localAmount, setLocalAmount] = useState<string | null>(null)
  const { topupInfo, topupAmount, paymentAmount, calculating } = props

  const waffoMethods = topupInfo.enable_waffo_topup
    ? (topupInfo.waffo_pay_methods ?? [])
    : []
  const creemProducts = topupInfo.enable_creem_topup
    ? (topupInfo.creem_products ?? [])
    : []
  const hasAmountTopup =
    topupInfo.enable_online_topup ||
    topupInfo.enable_stripe_topup ||
    topupInfo.enable_waffo_topup ||
    topupInfo.enable_waffo_pancake_topup
  const payMethods = topupInfo.pay_methods ?? []

  if (!hasAmountTopup && creemProducts.length === 0) {
    return (
      <Alert>
        <AlertDescription>
          {t(
            'Online topup is not enabled. Please use redemption code or contact administrator.'
          )}
        </AlertDescription>
      </Alert>
    )
  }

  const minTopup = getMinTopupAmount(topupInfo)
  const belowMinimum = topupAmount < minTopup
  const unitSymbol = getTopupUnitSymbol()
  const creditedText = formatCreditedQuota(getCreditedQuota(topupAmount), t)

  const handleAmountChange = (value: string) => {
    setLocalAmount(value)
    const numValue = parseInt(value) || 0
    if (numValue >= 0) {
      props.onTopupAmountChange(numValue)
    }
  }

  let paymentText: ReactNode
  if (calculating) {
    paymentText = <Skeleton className='h-7 w-20' />
  } else if (belowMinimum || paymentAmount <= 0) {
    paymentText = '—'
  } else {
    paymentText = formatCurrency(paymentAmount)
  }

  return (
    <div className='space-y-6'>
      {hasAmountTopup && (
        <>
          <Step number={1} title={t('Amount')}>
            {props.presetAmounts.length > 0 && (
              <div className='grid grid-cols-[repeat(auto-fill,minmax(min(100%,8.5rem),1fr))] gap-2 sm:gap-3'>
                {props.presetAmounts.map((preset) => (
                  <PresetButton
                    key={preset.value}
                    preset={preset}
                    selected={props.selectedPreset === preset.value}
                    discount={
                      preset.discount ||
                      topupInfo.discount?.[preset.value] ||
                      1.0
                    }
                    priceRatio={props.priceRatio}
                    onSelect={() => {
                      setLocalAmount(null)
                      props.onSelectPreset(preset)
                    }}
                  />
                ))}
              </div>
            )}

            <div className='space-y-1.5'>
              <label htmlFor='topup-amount' className='text-sm font-medium'>
                {t('Custom Amount')}
              </label>
              <InputGroup>
                <InputGroupAddon
                  align={unitSymbol ? 'inline-start' : 'inline-end'}
                >
                  <InputGroupText>{unitSymbol ?? t('Tokens')}</InputGroupText>
                </InputGroupAddon>
                <InputGroupInput
                  id='topup-amount'
                  type='number'
                  inputMode='numeric'
                  step={1}
                  min={minTopup}
                  value={localAmount ?? topupAmount.toString()}
                  onChange={(e) => handleAmountChange(e.target.value)}
                  aria-invalid={belowMinimum}
                  aria-describedby='topup-amount-hint'
                />
              </InputGroup>
              <p
                id='topup-amount-hint'
                className={cn(
                  'text-xs',
                  belowMinimum ? 'text-destructive' : 'text-muted-foreground'
                )}
              >
                {t('Minimum topup amount: {{amount}}', {
                  amount: formatTopupAmount(minTopup, t),
                })}
              </p>
            </div>

            <dl className='bg-muted/40 flex flex-wrap gap-x-8 gap-y-3 rounded-md border px-4 py-3'>
              <div className='min-w-0'>
                <dt className='text-muted-foreground text-sm'>
                  {t('Amount credited')}
                </dt>
                <dd className='mt-0.5 text-lg font-semibold break-words tabular-nums'>
                  {creditedText}
                </dd>
              </div>
              <div className='min-w-0'>
                <dt className='text-muted-foreground text-sm'>
                  {t('Actual Amount')}
                </dt>
                <dd className='mt-0.5 text-lg font-semibold break-words tabular-nums'>
                  {paymentText}
                </dd>
              </div>
            </dl>
          </Step>

          <Step number={2} title={t('Payment Method')}>
            {payMethods.length === 0 && waffoMethods.length === 0 ? (
              <Alert>
                <AlertDescription>
                  {t(
                    'No payment methods available. Please contact administrator.'
                  )}
                </AlertDescription>
              </Alert>
            ) : (
              <div className='space-y-4'>
                {payMethods.length > 0 && (
                  <div className='space-y-2'>
                    <MethodGrid>
                      {payMethods.map((method) => (
                        <MethodButton
                          key={method.type}
                          name={method.name}
                          icon={getPaymentIcon(
                            method.type,
                            'h-4 w-4',
                            method.icon,
                            method.name
                          )}
                          minimum={Math.max(method.min_topup || 0, minTopup)}
                          topupAmount={topupAmount}
                          loading={props.paymentLoading === method.type}
                          busy={!!props.paymentLoading}
                          onClick={() => props.onPaymentMethodSelect(method)}
                        />
                      ))}
                    </MethodGrid>
                    <p className='text-muted-foreground text-xs'>
                      {t('You can review the order before paying.')}
                    </p>
                  </div>
                )}

                {waffoMethods.length > 0 && (
                  <div className='space-y-2'>
                    <h4 className='text-sm font-medium'>
                      {t('Waffo Payment')}
                    </h4>
                    <MethodGrid>
                      {waffoMethods.map((method, index) => (
                        <MethodButton
                          key={`${method.name}-${index}`}
                          name={method.name}
                          icon={getPaymentIcon(
                            'waffo',
                            'h-4 w-4',
                            method.icon,
                            method.name
                          )}
                          minimum={topupInfo.waffo_min_topup || 0}
                          topupAmount={topupAmount}
                          loading={props.paymentLoading === `waffo-${index}`}
                          busy={!!props.paymentLoading}
                          onClick={() =>
                            props.onWaffoMethodSelect(method, index)
                          }
                        />
                      ))}
                    </MethodGrid>
                    <p className='text-muted-foreground text-xs'>
                      {t('Opens the payment page directly.')}
                    </p>
                  </div>
                )}
              </div>
            )}
          </Step>
        </>
      )}

      {creemProducts.length > 0 && (
        <div className={cn('space-y-3', hasAmountTopup && 'border-t pt-5')}>
          <h3 className='text-sm font-semibold'>{t('Creem Payment')}</h3>
          <CreemProductsSection
            products={creemProducts}
            onProductSelect={props.onCreemProductSelect}
          />
        </div>
      )}
    </div>
  )
}

function Step(props: { number: number; title: string; children: ReactNode }) {
  return (
    <div className='space-y-3'>
      <h3 className='flex items-center gap-2 text-sm font-semibold'>
        <span
          aria-hidden='true'
          className='bg-primary/10 text-primary flex size-6 shrink-0 items-center justify-center rounded-full text-xs tabular-nums'
        >
          {props.number}
        </span>
        {props.title}
      </h3>
      {props.children}
    </div>
  )
}

function PresetButton(props: {
  preset: PresetAmount
  selected: boolean
  discount: number
  priceRatio: number
  onSelect: () => void
}) {
  const { t } = useTranslation()
  const { preset } = props
  const { actualPrice, savedAmount, hasDiscount } = calculatePresetPricing(
    getPricingAmount(preset.value),
    props.priceRatio,
    props.discount
  )
  const amountText = formatTopupAmount(preset.value, t)
  const creditedText = formatCreditedQuota(getCreditedQuota(preset.value), t)

  return (
    <button
      type='button'
      aria-pressed={props.selected}
      onClick={props.onSelect}
      className={cn(
        'focus-visible:ring-ring flex min-w-0 flex-col gap-1 rounded-md border px-3 py-2.5 text-start transition-colors outline-none focus-visible:ring-2',
        props.selected
          ? 'border-primary bg-primary/5'
          : 'hover:border-foreground/40'
      )}
    >
      <span className='flex flex-wrap items-baseline justify-between gap-x-2'>
        <span className='text-base font-semibold break-words tabular-nums sm:text-lg'>
          {amountText}
        </span>
        {hasDiscount && (
          <span className='text-primary text-xs font-medium'>
            {getDiscountLabel(props.discount, t)}
          </span>
        )}
      </span>
      {creditedText !== amountText && (
        <span className='text-muted-foreground text-xs'>
          {t('Credited {{amount}}', { amount: creditedText })}
        </span>
      )}
      <span className='text-muted-foreground text-xs'>
        {t('Pay {{amount}}', { amount: formatCurrency(actualPrice) })}
      </span>
      {hasDiscount && savedAmount > 0 && (
        <span className='text-primary text-xs'>
          {t('Save {{amount}}', { amount: formatCurrency(savedAmount) })}
        </span>
      )}
    </button>
  )
}

function MethodGrid(props: { children: ReactNode }) {
  return (
    <div className='grid grid-cols-[repeat(auto-fill,minmax(min(100%,10rem),1fr))] items-start gap-2 sm:gap-3'>
      {props.children}
    </div>
  )
}

/** 不能用时把原因写在按钮下面：禁用的按钮不响应悬停，提示放在悬停里看不到。 */
function MethodButton(props: {
  name: string
  icon: ReactNode
  minimum: number
  topupAmount: number
  loading: boolean
  busy: boolean
  onClick: () => void
}) {
  const { t } = useTranslation()
  const belowMinimum = props.minimum > props.topupAmount

  return (
    <div className='min-w-0 space-y-1'>
      <Button
        variant='outline'
        className='h-auto min-h-10 w-full justify-start py-2 text-start whitespace-normal'
        disabled={belowMinimum || props.busy}
        onClick={props.onClick}
      >
        {props.loading ? <Loader2 className='animate-spin' /> : props.icon}
        <span className='min-w-0 break-words'>{props.name}</span>
      </Button>
      {belowMinimum && (
        <p className='text-muted-foreground text-xs'>
          {t('Minimum topup amount: {{amount}}', {
            amount: formatTopupAmount(props.minimum, t),
          })}
        </p>
      )}
    </div>
  )
}
