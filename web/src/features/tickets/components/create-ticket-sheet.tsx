import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { useAuthStore } from '@/stores/auth-store'
import { getRequestErrorMessage } from '@/lib/api'
import { displayAmountToQuota, formatQuotaWithCurrency } from '@/lib/currency'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Textarea } from '@/components/ui/textarea'
import { EditorSheet } from '@/components/editor-sheet'
import { InlineError } from '@/components/inline-error'
import { Segmented } from '@/components/segmented'
import { createRefundTicket, createTicket, fetchOwnQuota } from '../api'
import { useTicketAttachments } from '../hooks/use-ticket-attachments'
import { TICKET_PRIORITY, type TicketPriority, type TicketType } from '../types'
import { AttachmentPicker } from './attachment-picker'

type Props = {
  open: boolean
  onOpenChange: (open: boolean) => void
  onCreated: () => void
}

const PRIORITY_OPTIONS: Array<{ value: TicketPriority; labelKey: string }> = [
  { value: TICKET_PRIORITY.HIGH, labelKey: 'High priority' },
  { value: TICKET_PRIORITY.NORMAL, labelKey: 'Normal priority' },
  { value: TICKET_PRIORITY.LOW, labelKey: 'Low priority' },
]

type TicketKind = Exclude<TicketType, 'invoice'>

/** 两种类型共用一份草稿：主题、优先级、说明切换类型后都还在 */
type Draft = {
  subject: string
  priority: TicketPriority
  content: string
  // eflow: 退款只走支付宝。
  //   - 微信大额必须加好友再转账，沟通成本高；
  //   - 银行卡和"其他"过去几乎没人选；
  //   - 只留支付宝意味着付款链路统一为「实名 + 手机号」，省得审核逐张工单还要判断渠道。
  // 旧工单（数据库里 payee_type=wechat / bank / other）的展示仍由 refund-detail-card 兜住，不影响历史数据。
  refundAmount: string
  payeeName: string
  payeeAccount: string
  /** null 表示没改过，用注册邮箱 */
  contact: string | null
}

const EMPTY_DRAFT: Draft = {
  subject: '',
  priority: TICKET_PRIORITY.NORMAL,
  content: '',
  refundAmount: '',
  payeeName: '',
  payeeAccount: '',
  contact: null,
}

// 退款表单两列：够宽并排，不够自动换行（面板在内容区之外，不能用内容区断点）
const TWO_COLUMNS = 'grid gap-4 grid-cols-[repeat(auto-fit,minmax(14rem,1fr))]'

/** 新建工单。关闭面板保留草稿，提交成功后才清空 */
export function CreateTicketSheet({ open, onOpenChange, onCreated }: Props) {
  const { t } = useTranslation()
  const userEmail = useAuthStore((s) => s.auth.user?.email) ?? ''
  const [kind, setKind] = useState<TicketKind>('general')
  const [draft, setDraft] = useState<Draft>(EMPTY_DRAFT)
  const [submitting, setSubmitting] = useState(false)
  const attachmentState = useTicketAttachments()
  const refund = kind === 'refund'
  const patch = (next: Partial<Draft>) =>
    setDraft((previous) => ({ ...previous, ...next }))

  // 可用额度只用来提示，读不到也能提交，后端会再校验
  const ownQuota = useQuery({
    queryKey: ['tickets', 'own-quota'],
    queryFn: ({ signal }) => fetchOwnQuota(signal),
    enabled: open && refund,
    staleTime: 0,
    retry: false,
    meta: { handlesServerError: true },
  })

  const contact = draft.contact ?? userEmail
  const amount = Number(draft.refundAmount)
  const refundQuota = Number.isFinite(amount) ? displayAmountToQuota(amount) : 0
  const exceedsQuota =
    ownQuota.data !== undefined && refundQuota > ownQuota.data
  const amountValid = refundQuota > 0 && !exceedsQuota
  // eflow: 支付宝绑定手机号校验 —— 1[3-9] 开头 11 位数字。允许中间有空格便于粘贴，但提交前 strip。
  const payeePhone = draft.payeeAccount.replace(/\s+/g, '')
  const phoneValid = /^1[3-9]\d{9}$/.test(payeePhone)

  const canSubmit =
    !submitting &&
    draft.subject.trim().length > 0 &&
    (refund
      ? draft.payeeName.trim().length > 0 &&
        phoneValid &&
        contact.trim().length > 0 &&
        amountValid
      : draft.content.trim().length > 0 && !attachmentState.uploading)

  const submit = async () => {
    if (!canSubmit) return
    setSubmitting(true)
    const subject = draft.subject.trim()
    const content = draft.content.trim()
    try {
      if (refund) {
        await createRefundTicket({
          subject,
          priority: draft.priority,
          refund_quota: refundQuota,
          payee_type: 'alipay',
          payee_name: draft.payeeName.trim(),
          payee_account: payeePhone,
          contact: contact.trim(),
          reason: content || subject,
        })
        toast.success(t('Refund ticket created; quota frozen'))
        window.dispatchEvent(new CustomEvent('user-quota-changed'))
        // 退款工单不带附件，切换类型前传的附件不再需要
        void attachmentState.discardAll()
      } else {
        await createTicket({
          type: 'general',
          subject,
          priority: draft.priority,
          content,
          attachment_ids: attachmentState.attachments.map((a) => a.id),
        })
        toast.success(t('Ticket created'))
        attachmentState.reset()
      }
      setDraft(EMPTY_DRAFT)
      setKind('general')
      onCreated()
      onOpenChange(false)
    } catch (e) {
      toast.error(getRequestErrorMessage(e, t('Failed to create ticket')))
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <EditorSheet
      open={open}
      onOpenChange={(next) => {
        if (!submitting) onOpenChange(next)
      }}
      title={t('New ticket')}
      description={
        <>
          {t('Need an invoice?')}{' '}
          <Link
            to='/topup-history'
            search={{ invoice: true }}
            className='text-primary underline underline-offset-4'
          >
            {t('Request invoice')}
          </Link>
        </>
      }
      footer={
        <>
          <Button
            variant='outline'
            onClick={() => onOpenChange(false)}
            disabled={submitting}
          >
            {t('Cancel')}
          </Button>
          <Button onClick={() => void submit()} disabled={!canSubmit}>
            {refund ? t('Submit refund request') : t('Submit ticket')}
          </Button>
        </>
      }
    >
      <div className='space-y-4'>
        <Segmented<TicketKind>
          aria-label={t('Type')}
          value={kind}
          options={[
            { value: 'general', label: t('General') },
            { value: 'refund', label: t('Refund') },
          ]}
          onChange={setKind}
        />
        <div className='space-y-1.5'>
          <Label htmlFor='ticket-subject'>{t('Subject')}</Label>
          <Input
            id='ticket-subject'
            value={draft.subject}
            onChange={(e) => patch({ subject: e.target.value })}
            placeholder={t('A short summary')}
            maxLength={200}
          />
        </div>
        <div className={TWO_COLUMNS}>
          <div className='space-y-1.5'>
            <Label htmlFor='ticket-priority'>{t('Priority')}</Label>
            <Select
              value={String(draft.priority)}
              onValueChange={(v) =>
                patch({ priority: Number(v) as TicketPriority })
              }
            >
              <SelectTrigger id='ticket-priority' className='w-full'>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {PRIORITY_OPTIONS.map((opt) => (
                  <SelectItem key={opt.value} value={String(opt.value)}>
                    {t(opt.labelKey)}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
          {refund && (
            <div className='space-y-1.5'>
              <Label htmlFor='ticket-refund-amount'>{t('Refund amount')}</Label>
              <Input
                id='ticket-refund-amount'
                type='number'
                min={0}
                step='0.01'
                value={draft.refundAmount}
                onChange={(e) => patch({ refundAmount: e.target.value })}
                placeholder={t('Amount in displayed currency')}
                aria-invalid={exceedsQuota}
              />
              {ownQuota.isError ? (
                <InlineError
                  message={t('Failed to load available quota')}
                  onRetry={() => void ownQuota.refetch()}
                  retrying={ownQuota.isFetching}
                />
              ) : (
                <p className='text-muted-foreground text-xs'>
                  {ownQuota.data === undefined
                    ? t('Loading available quota…')
                    : t('Available: {{amount}}', {
                        amount: formatQuotaWithCurrency(ownQuota.data),
                      })}
                  {amountValid &&
                    ` · ${t('Will freeze: {{amount}}', {
                      amount: formatQuotaWithCurrency(refundQuota),
                    })}`}
                </p>
              )}
              {exceedsQuota && (
                <p className='text-destructive text-xs'>
                  {t('Refund amount exceeds available quota')}
                </p>
              )}
            </div>
          )}
        </div>
        {refund && (
          <>
            <div className={TWO_COLUMNS}>
              <div className='space-y-1.5'>
                <Label htmlFor='ticket-payee-name'>
                  {t('Alipay real name')}
                </Label>
                <Input
                  id='ticket-payee-name'
                  value={draft.payeeName}
                  onChange={(e) => patch({ payeeName: e.target.value })}
                  placeholder={t('Name on the Alipay account')}
                  maxLength={128}
                />
              </div>
              <div className='space-y-1.5'>
                <Label htmlFor='ticket-payee-phone'>
                  {t('Alipay phone number')}
                </Label>
                <Input
                  id='ticket-payee-phone'
                  type='tel'
                  inputMode='numeric'
                  value={draft.payeeAccount}
                  onChange={(e) => patch({ payeeAccount: e.target.value })}
                  placeholder={t('11-digit mobile bound to Alipay')}
                  maxLength={32}
                  aria-invalid={payeePhone.length > 0 && !phoneValid}
                />
                {payeePhone.length > 0 && !phoneValid && (
                  <p className='text-destructive text-xs'>
                    {t(
                      'Please enter a valid 11-digit mainland China mobile number'
                    )}
                  </p>
                )}
              </div>
            </div>
            <p className='text-muted-foreground -mt-2 text-xs'>
              {t(
                'Refunds are issued via Alipay only. Large transfers fail without a real name match, so both fields are required.'
              )}
            </p>
            <div className='space-y-1.5'>
              <Label htmlFor='ticket-contact'>{t('Contact email')}</Label>
              <Input
                id='ticket-contact'
                type='email'
                value={contact}
                onChange={(e) => patch({ contact: e.target.value })}
                placeholder={t('Defaults to your registered email')}
                maxLength={128}
              />
            </div>
          </>
        )}
        <div
          className='space-y-1.5'
          onPasteCapture={
            refund ? undefined : (e) => attachmentState.handlePaste(e)
          }
        >
          <Label htmlFor='ticket-content'>
            {refund ? t('Refund reason') : t('Description')}
          </Label>
          <Textarea
            id='ticket-content'
            value={draft.content}
            onChange={(e) => patch({ content: e.target.value })}
            rows={6}
            maxLength={5000}
            placeholder={
              refund
                ? t('Optional: explain why a refund is needed')
                : t('Describe the issue in detail')
            }
          />
          {!refund && (
            <AttachmentPicker
              className='pt-1.5'
              state={attachmentState}
              disabled={submitting}
            />
          )}
        </div>
      </div>
    </EditorSheet>
  )
}
