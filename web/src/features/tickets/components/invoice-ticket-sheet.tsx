import { useEffect, useRef, useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { useAuthStore } from '@/stores/auth-store'
import { getRequestErrorMessage } from '@/lib/api'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Skeleton } from '@/components/ui/skeleton'
import { Textarea } from '@/components/ui/textarea'
import { EditorSheet } from '@/components/editor-sheet'
import { InlineError } from '@/components/inline-error'
import { Segmented } from '@/components/segmented'
import { getPaymentMethodLabel } from '@/features/topup-history/constants'
import { formatPaymentAmount } from '@/features/topup-history/lib'
import { createInvoiceTicket, fetchEligibleInvoiceOrders } from '../api'
import { TICKET_LIST_QUERY_KEY } from '../lib/ticket-list-view'
import { formatTicketTimestamp } from '../lib/ticket-utils'
import { TICKET_PRIORITY, type EligibleTopUpOrder } from '../types'

type Props = {
  open: boolean
  onOpenChange: (open: boolean) => void
}

type InvoiceType = 'personal' | 'enterprise'

type Draft = {
  type: InvoiceType
  /** 抬头：个人姓名 / 公司全称 */
  title: string
  taxNumber: string
  bankName: string
  bankAccount: string
  companyAddress: string
  companyPhone: string
  /** null 表示没改过，用注册邮箱 */
  email: string | null
  notes: string
}

const EMPTY_DRAFT: Draft = {
  type: 'personal',
  title: '',
  taxNumber: '',
  bankName: '',
  bankAccount: '',
  companyAddress: '',
  companyPhone: '',
  email: null,
  notes: '',
}

const ELIGIBLE_ORDERS_KEY = ['tickets', 'invoice-orders'] as const
const NO_ORDERS: EligibleTopUpOrder[] = []

/**
 * 申请发票：填写 → 确认单张金额要求 → 提交，两步在同一个面板里。
 * 关闭面板保留草稿，提交成功后才清空。
 */
export function InvoiceTicketSheet({ open, onOpenChange }: Props) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const userEmail = useAuthStore((s) => s.auth.user?.email) ?? ''
  const [draft, setDraft] = useState<Draft>(EMPTY_DRAFT)
  const [selected, setSelected] = useState<ReadonlySet<number>>(new Set())
  const [confirming, setConfirming] = useState(false)
  const [submitting, setSubmitting] = useState(false)
  const submissionPending = useRef(false)
  const notesRef = useRef<HTMLTextAreaElement>(null)
  const patch = (next: Partial<Draft>) =>
    setDraft((previous) => ({ ...previous, ...next }))

  const ordersQuery = useQuery({
    queryKey: ELIGIBLE_ORDERS_KEY,
    queryFn: fetchEligibleInvoiceOrders,
    enabled: open,
    staleTime: 0,
    retry: false,
    meta: { handlesServerError: true },
  })
  const orders = ordersQuery.data ?? NO_ORDERS
  // 以最新的可开票订单为准，之前勾选、现在已不能开票的订单不算
  const selectedOrders = orders.filter((order) => selected.has(order.id))
  const totalMoney = selectedOrders.reduce(
    (sum, order) => sum + (Number(order.money) || 0),
    0
  )
  const allSelected =
    orders.length > 0 && selectedOrders.length === orders.length

  // eflow: 中国式发票场景区分个人/企业。个人发票不需要税号和公司信息；
  // 后端只校验抬头、邮箱、订单，企业的税号必填由这里保证。
  const enterprise = draft.type === 'enterprise'
  const email = draft.email ?? userEmail
  const canContinue =
    selectedOrders.length > 0 &&
    draft.title.trim().length > 0 &&
    (!enterprise || draft.taxNumber.trim().length > 0) &&
    /\S+@\S+\.\S+/.test(email.trim())

  const toggle = (id: number) => {
    const next = new Set(selected)
    if (!next.delete(id)) next.add(id)
    setSelected(next)
  }

  const backToNotes = () => {
    setConfirming(false)
    requestAnimationFrame(() => notesRef.current?.focus())
  }

  const submit = async () => {
    if (!canContinue || submissionPending.current) return
    submissionPending.current = true
    setSubmitting(true)
    // 只提交当前类型看得见的字段，切换类型前填过的公司信息不带上
    const companyField = (value: string) =>
      enterprise ? value.trim() || undefined : undefined
    try {
      const subject = t('Invoice request ({{n}} orders)', {
        n: selectedOrders.length,
      })
      await createInvoiceTicket({
        subject,
        priority: TICKET_PRIORITY.NORMAL,
        content: draft.notes.trim() || subject,
        company_name: draft.title.trim(),
        tax_number: enterprise ? draft.taxNumber.trim() : '',
        bank_name: companyField(draft.bankName),
        bank_account: companyField(draft.bankAccount),
        company_address: companyField(draft.companyAddress),
        company_phone: companyField(draft.companyPhone),
        email: email.trim(),
        topup_order_ids: selectedOrders.map((order) => order.id),
      })
      toast.success(t('Invoice ticket created'))
      setDraft(EMPTY_DRAFT)
      setSelected(new Set())
      setConfirming(false)
      onOpenChange(false)
      queryClient.removeQueries({ queryKey: ELIGIBLE_ORDERS_KEY })
      void queryClient.invalidateQueries({ queryKey: TICKET_LIST_QUERY_KEY })
    } catch (e) {
      // 留在面板里：回到填写，改完可以再提交
      setConfirming(false)
      toast.error(
        getRequestErrorMessage(e, t('Failed to create invoice ticket'))
      )
    } finally {
      submissionPending.current = false
      setSubmitting(false)
    }
  }

  const footer = confirming ? (
    <>
      <Button variant='outline' disabled={submitting} onClick={backToNotes}>
        {t('Back to notes')}
      </Button>
      <Button
        disabled={!canContinue || submitting}
        onClick={() => void submit()}
      >
        {t('Confirmed, submit request')}
      </Button>
    </>
  ) : (
    <>
      <Button variant='outline' onClick={() => onOpenChange(false)}>
        {t('Cancel')}
      </Button>
      <Button disabled={!canContinue} onClick={() => setConfirming(true)}>
        {t('Next')}
      </Button>
    </>
  )

  return (
    <EditorSheet
      open={open}
      onOpenChange={(next) => {
        if (submissionPending.current) return
        // 确认步骤里按 Esc 或点关闭，先回到填写
        if (!next && confirming) backToNotes()
        else onOpenChange(next)
      }}
      title={t('Request invoice')}
      description={
        confirming
          ? undefined
          : t(
              'Pick the topup orders to invoice and provide the billing information.'
            )
      }
      footer={footer}
    >
      {confirming ? (
        <ConfirmStep
          rows={[
            [
              t('Eligible orders'),
              t('{{count}} selected', { count: selectedOrders.length }),
            ],
            [t('Total amount'), formatPaymentAmount(totalMoney)],
            [t('Invoice type'), enterprise ? t('Enterprise') : t('Personal')],
            [
              enterprise
                ? t('Title (company full name)')
                : t('Title (personal name)'),
              draft.title.trim(),
            ],
            ...(enterprise
              ? ([
                  [t('Tax number'), draft.taxNumber.trim()],
                  [t('Bank name'), draft.bankName.trim()],
                  [t('Bank account'), draft.bankAccount.trim()],
                  [t('Company address'), draft.companyAddress.trim()],
                  [t('Company phone'), draft.companyPhone.trim()],
                ] as [string, string][])
              : []),
            [t('Email for invoice delivery'), email.trim()],
            [t('Notes'), draft.notes.trim() || '—'],
          ]}
        />
      ) : (
        <div className='space-y-5'>
          <section className='space-y-2'>
            <div className='flex flex-wrap items-center justify-between gap-2'>
              <h3 className='text-sm font-semibold'>{t('Eligible orders')}</h3>
              {orders.length > 0 && (
                <div className='flex items-center gap-2'>
                  <span className='text-muted-foreground text-sm tabular-nums'>
                    {t('Total: ¥{{amount}}', { amount: totalMoney.toFixed(2) })}
                  </span>
                  <Button
                    type='button'
                    variant='ghost'
                    size='sm'
                    onClick={() =>
                      setSelected(
                        new Set(allSelected ? [] : orders.map((o) => o.id))
                      )
                    }
                  >
                    {allSelected ? t('Deselect all') : t('Select all')}
                  </Button>
                </div>
              )}
            </div>
            {ordersQuery.isError && (
              <InlineError
                className='rounded-lg border p-4'
                message={t('Failed to load invoice eligible orders')}
                onRetry={() => void ordersQuery.refetch()}
                retrying={ordersQuery.isFetching}
              />
            )}
            {ordersQuery.isPending && (
              <div className='space-y-2 rounded-lg border p-3'>
                {[0, 1, 2].map((i) => (
                  <Skeleton key={i} className='h-10 w-full' />
                ))}
              </div>
            )}
            {ordersQuery.isSuccess && orders.length === 0 && (
              <div className='text-muted-foreground rounded-lg border p-6 text-center text-sm'>
                {t('No orders eligible for invoice')}
              </div>
            )}
            {orders.length > 0 && (
              <ul className='max-h-60 divide-y overflow-y-auto rounded-lg border'>
                {orders.map((order) => (
                  <OrderRow
                    key={order.id}
                    order={order}
                    checked={selected.has(order.id)}
                    onToggle={() => toggle(order.id)}
                  />
                ))}
              </ul>
            )}
          </section>

          <section className='space-y-1.5'>
            <div className='text-sm leading-none font-medium'>
              {t('Invoice type')}
            </div>
            <Segmented<InvoiceType>
              aria-label={t('Invoice type')}
              value={draft.type}
              options={[
                { value: 'personal', label: t('Personal') },
                { value: 'enterprise', label: t('Enterprise') },
              ]}
              onChange={(type) => patch({ type })}
            />
          </section>

          <section className='grid grid-cols-[repeat(auto-fit,minmax(14rem,1fr))] gap-4'>
            <Field
              id='invoice-title'
              className='col-span-full'
              required
              label={
                enterprise
                  ? t('Title (company full name)')
                  : t('Title (personal name)')
              }
              placeholder={
                enterprise ? t('Company full name') : t('Personal name')
              }
              value={draft.title}
              maxLength={255}
              onChange={(title) => patch({ title })}
            />
            {enterprise && (
              <>
                <Field
                  id='invoice-tax-number'
                  className='col-span-full'
                  required
                  label={t('Tax number')}
                  value={draft.taxNumber}
                  maxLength={64}
                  onChange={(taxNumber) => patch({ taxNumber })}
                />
                <Field
                  id='invoice-bank-name'
                  label={t('Bank name')}
                  value={draft.bankName}
                  maxLength={255}
                  onChange={(bankName) => patch({ bankName })}
                />
                <Field
                  id='invoice-bank-account'
                  label={t('Bank account')}
                  value={draft.bankAccount}
                  maxLength={128}
                  onChange={(bankAccount) => patch({ bankAccount })}
                />
                <Field
                  id='invoice-company-address'
                  label={t('Company address')}
                  value={draft.companyAddress}
                  maxLength={512}
                  onChange={(companyAddress) => patch({ companyAddress })}
                />
                <Field
                  id='invoice-company-phone'
                  label={t('Company phone')}
                  value={draft.companyPhone}
                  maxLength={32}
                  onChange={(companyPhone) => patch({ companyPhone })}
                />
              </>
            )}
            <Field
              id='invoice-email'
              className='col-span-full'
              type='email'
              required
              label={t('Email for invoice delivery')}
              placeholder='you@example.com'
              value={email}
              maxLength={128}
              onChange={(value) => patch({ email: value })}
            />
            <div className='col-span-full space-y-1.5'>
              <Label htmlFor='invoice-notes'>{t('Notes')}</Label>
              <Textarea
                id='invoice-notes'
                ref={notesRef}
                value={draft.notes}
                onChange={(e) => patch({ notes: e.target.value })}
                rows={3}
                maxLength={2000}
                placeholder={t(
                  'Specify any per-invoice amount limit or split-invoice requirements here.'
                )}
              />
            </div>
          </section>
        </div>
      )}
    </EditorSheet>
  )
}

function Field(props: {
  id: string
  label: string
  value: string
  maxLength: number
  onChange: (value: string) => void
  type?: 'text' | 'email'
  placeholder?: string
  required?: boolean
  className?: string
}) {
  return (
    <div className={cn('space-y-1.5', props.className)}>
      <Label htmlFor={props.id}>
        {props.label}
        {props.required && <span className='text-destructive'>*</span>}
      </Label>
      <Input
        id={props.id}
        type={props.type}
        required={props.required}
        value={props.value}
        maxLength={props.maxLength}
        placeholder={props.placeholder}
        onChange={(e) => props.onChange(e.target.value)}
      />
    </div>
  )
}

function OrderRow({
  order,
  checked,
  onToggle,
}: {
  order: EligibleTopUpOrder
  checked: boolean
  onToggle: () => void
}) {
  const { t } = useTranslation()
  const id = `invoice-order-${order.id}`
  return (
    <li>
      <label
        htmlFor={id}
        className={cn(
          'hover:bg-accent/40 flex w-full cursor-pointer items-center gap-3 px-3 py-2 text-start transition-colors',
          checked && 'bg-primary/5'
        )}
      >
        <Checkbox id={id} checked={checked} onCheckedChange={onToggle} />
        <span className='min-w-0 flex-1 space-y-0.5'>
          <span className='block font-mono text-xs break-all'>
            {order.trade_no}
          </span>
          <span className='text-muted-foreground flex flex-wrap gap-x-2 text-xs'>
            <span>{getPaymentMethodLabel(order.payment_method, t)}</span>
            <span className='tabular-nums'>
              {formatTicketTimestamp(order.create_time)}
            </span>
          </span>
        </span>
        <span className='shrink-0 text-sm font-medium tabular-nums'>
          {formatPaymentAmount(order.money)}
        </span>
      </label>
    </li>
  )
}

function ConfirmStep({ rows }: { rows: [string, string][] }) {
  const { t } = useTranslation()
  const headingRef = useRef<HTMLHeadingElement>(null)
  // 换步骤后从头看起，读屏也从这里开始
  useEffect(() => headingRef.current?.focus(), [])

  return (
    <div className='space-y-4'>
      <div className='space-y-1.5'>
        <h3
          ref={headingRef}
          tabIndex={-1}
          className='text-base font-semibold outline-none'
        >
          {t('Confirm per-invoice amount requirements')}
        </h3>
        <p className='text-muted-foreground text-sm leading-6'>
          {t(
            'Please confirm your reimbursement policy for each invoice, including the amount limit, any specified amount, and whether invoices need to be split. Describe any special requirements in the notes before submitting.'
          )}
        </p>
      </div>
      <dl className='divide-y rounded-lg border text-sm'>
        {rows
          .filter(([, value]) => value)
          .map(([label, value]) => (
            <div
              key={label}
              className='flex flex-wrap justify-between gap-x-6 gap-y-1 px-4 py-2.5'
            >
              <dt className='text-muted-foreground'>{label}</dt>
              <dd className='min-w-0 font-medium wrap-anywhere whitespace-pre-wrap'>
                {value}
              </dd>
            </div>
          ))}
      </dl>
    </div>
  )
}
