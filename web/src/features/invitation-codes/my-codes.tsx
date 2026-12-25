import { useState } from 'react'
import { useIsFetching, useQuery, useQueryClient } from '@tanstack/react-query'
import type { TFunction } from 'i18next'
import { Plus, RefreshCw, Settings2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { getRequestErrorMessage } from '@/lib/api'
import { translateServerText } from '@/lib/server-error-message'
import { cn } from '@/lib/utils'
import { useIsStaff } from '@/hooks/use-admin'
import { useCopyToClipboard } from '@/hooks/use-copy-to-clipboard'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { EditorSheet } from '@/components/editor-sheet'
import { SectionPageLayout } from '@/components/layout'
import { StatGroup, type StatItem } from '@/components/stat-group'
import { formatPaymentAmount, paymentStat } from '@/features/topup-history/lib'
import {
  fetchMyInvitationCodeQuota,
  generateMyInvitationCode,
  type GenerateMyInvitationCodePayload,
} from './api'
import { MyCodesList } from './components/my-codes-list'
import { MY_INVITATION_CODES_QUERY_KEY } from './lib'
import type { MyInvitationCodeQuota } from './types'

/** 距离某个时刻还有多久：一天以内按小时，其余按天；已过去或没有时返回 null */
function formatTimeUntil(unixSec: number, t: TFunction): string | null {
  const diffMs = unixSec * 1000 - Date.now()
  if (!unixSec || diffMs <= 0) return null
  const days = Math.ceil(diffMs / 86_400_000)
  return days <= 1
    ? t('{{count}} hours', { count: Math.ceil(diffMs / 3_600_000) })
    : t('{{count}} days', { count: days })
}

/** 只列出设了限制的项；都没限制时返回空数组，不显示统计卡 */
function quotaItems(
  quota: MyInvitationCodeQuota,
  t: TFunction,
  locale: string
): StatItem[] {
  const items: StatItem[] = []
  if (quota.limit >= 0) {
    items.push({
      key: 'lifetime',
      label: t('Lifetime quota'),
      value: { text: `${quota.used} / ${quota.limit}` },
      hint: t('Remaining: {{n}}', { n: quota.remaining }),
    })
  }
  if (quota.monthly_limit > 0) {
    const resetIn = formatTimeUntil(quota.monthly_next_reset_at, t)
    items.push({
      key: 'monthly',
      label: t('Rolling 30-day quota'),
      value: { text: `${quota.monthly_used} / ${quota.monthly_limit}` },
      hint: resetIn
        ? t('Next slot in {{when}}', { when: resetIn })
        : t('Remaining: {{n}}', { n: quota.monthly_remaining }),
    })
  }
  if (quota.min_account_age_days > 0) {
    items.push({
      key: 'age',
      label: t('Account age'),
      value: { text: t('{{count}} days', { count: quota.account_age_days }) },
      hint:
        quota.account_age_days >= quota.min_account_age_days
          ? t('Threshold reached')
          : t('Min required: {{n}}d', { n: quota.min_account_age_days }),
    })
  }
  if (quota.min_topup_money > 0) {
    // 累计充值是各订单的实付金额（人民币），与充值账单同一口径
    items.push({
      key: 'topup',
      label: t('Cumulative top-up'),
      value: paymentStat(quota.user_topup_money, locale),
      hint:
        quota.user_topup_money >= quota.min_topup_money
          ? t('Threshold reached')
          : t('Required: {{amount}}', {
              amount: formatPaymentAmount(quota.min_topup_money),
            }),
    })
  }
  return items
}

export function MyInvitationCodes() {
  const { t, i18n } = useTranslation()
  const queryClient = useQueryClient()
  const { copyToClipboard } = useCopyToClipboard()
  // eflow: 客服 (role>=5) / admin 可以批量生成、自定义参数。
  const isStaff = useIsStaff()
  const [customizeOpen, setCustomizeOpen] = useState(false)
  const [generating, setGenerating] = useState(false)
  const refreshing =
    useIsFetching({ queryKey: MY_INVITATION_CODES_QUERY_KEY }) > 0

  const quotaQuery = useQuery({
    queryKey: [...MY_INVITATION_CODES_QUERY_KEY, 'quota'],
    queryFn: ({ signal }) => fetchMyInvitationCodeQuota(signal),
    retry: false,
    meta: { handlesServerError: true },
  })
  const quota = quotaQuery.data
  const items = quota ? quotaItems(quota, t, i18n.language) : []

  // 列表和额度一起刷新
  const refresh = () =>
    queryClient.invalidateQueries({ queryKey: MY_INVITATION_CODES_QUERY_KEY })

  const generate = async (payload?: GenerateMyInvitationCodePayload) => {
    if (!quota?.can_generate || generating) return
    setGenerating(true)
    try {
      const result = await generateMyInvitationCode(payload)
      const codes = Array.isArray(result) ? result : [result]
      toast.success(
        codes.length === 1
          ? t('Invitation code generated')
          : t('{{n}} invitation codes generated', { n: codes.length })
      )
      setCustomizeOpen(false)
      // 生成后直接复制；多个时每行一个
      void copyToClipboard(codes.map((c) => c.code).join('\n'))
      await refresh()
    } catch (e) {
      toast.error(getRequestErrorMessage(e, t('Operation failed')))
    } finally {
      setGenerating(false)
    }
  }

  return (
    <>
      <SectionPageLayout>
        <SectionPageLayout.Title>
          {t('My invitation codes')}
        </SectionPageLayout.Title>
        <SectionPageLayout.Actions>
          <Button
            type='button'
            variant='outline'
            size='sm'
            disabled={refreshing}
            onClick={() => void refresh()}
          >
            <RefreshCw
              className={cn('size-3.5', refreshing && 'animate-spin')}
            />
            {t('Refresh')}
          </Button>
          {isStaff && (
            <Button
              type='button'
              variant='outline'
              size='sm'
              disabled={!quota?.can_generate || generating}
              onClick={() => setCustomizeOpen(true)}
            >
              <Settings2 className='size-3.5' />
              {t('Customize')}
            </Button>
          )}
          <Button
            type='button'
            size='sm'
            disabled={!quota?.can_generate || generating}
            onClick={() => void generate()}
          >
            <Plus className='size-3.5' />
            {t('Generate a new code')}
          </Button>
        </SectionPageLayout.Actions>
        <SectionPageLayout.Content>
          <div className='space-y-4'>
            {(quotaQuery.isError || items.length > 0) && (
              <StatGroup
                aria-label={t('Quota')}
                items={items}
                error={quotaQuery.isError}
                errorMessage={t('Failed to load invitation code quota')}
                onRetry={() => void quotaQuery.refetch()}
                retrying={quotaQuery.isFetching}
              />
            )}
            {quota && !quota.can_generate && quota.reason && (
              <p className='bg-muted/40 text-muted-foreground rounded-lg border px-4 py-2.5 text-sm'>
                {translateServerText(t, quota.reason)}
              </p>
            )}
            <MyCodesList />
          </div>
        </SectionPageLayout.Content>
      </SectionPageLayout>

      {isStaff && quota && (
        <CustomizeSheet
          open={customizeOpen}
          onOpenChange={setCustomizeOpen}
          quota={quota}
          generating={generating}
          onGenerate={(payload) => void generate(payload)}
        />
      )}
    </>
  )
}

type CustomizeSheetProps = {
  open: boolean
  onOpenChange: (open: boolean) => void
  quota: MyInvitationCodeQuota
  generating: boolean
  onGenerate: (payload: GenerateMyInvitationCodePayload) => void
}

/** 批量 / 自定义生成。次数和天数留空按全局策略；次数 0 = 不限，天数 0 = 永久 */
function CustomizeSheet(props: CustomizeSheetProps) {
  const { open, onOpenChange, quota, generating, onGenerate } = props
  const { t } = useTranslation()
  const [count, setCount] = useState('1')
  const [maxUses, setMaxUses] = useState('')
  const [validDays, setValidDays] = useState('')
  const total = Math.max(1, Math.min(100, Math.floor(Number(count)) || 1))

  const submit = () => {
    const payload: GenerateMyInvitationCodePayload = { count: total }
    if (maxUses.trim() !== '') {
      const uses = Number(maxUses)
      if (!Number.isFinite(uses) || uses < 0) {
        toast.error(t('Max uses must be ≥ 0 (0 = unlimited)'))
        return
      }
      payload.max_uses = Math.floor(uses)
    }
    if (validDays.trim() !== '') {
      const days = Number(validDays)
      if (!Number.isFinite(days) || days < 0) {
        toast.error(t('Valid days must be ≥ 0 (0 = permanent)'))
        return
      }
      payload.expired_time =
        days === 0
          ? 0
          : Math.floor(Date.now() / 1000) + Math.floor(days) * 86400
    }
    onGenerate(payload)
  }

  const fields = [
    {
      id: 'staff-ic-count',
      label: t('Quantity'),
      hint: '1-100',
      min: 1,
      max: 100,
      value: count,
      onChange: setCount,
    },
    {
      id: 'staff-ic-max-uses',
      label: t('Max uses per code'),
      hint: t('0 = unlimited, blank = default'),
      min: 0,
      placeholder: String(quota.default_code_max_uses),
      value: maxUses,
      onChange: setMaxUses,
    },
    {
      id: 'staff-ic-valid-days',
      label: t('Valid days'),
      hint: t('0 = permanent, blank = default'),
      min: 0,
      placeholder: String(quota.default_code_valid_days),
      value: validDays,
      onChange: setValidDays,
    },
  ]

  return (
    <EditorSheet
      open={open}
      onOpenChange={(next) => {
        if (!generating) onOpenChange(next)
      }}
      width='narrow'
      title={t('Customize')}
      footer={
        <>
          <Button
            variant='outline'
            disabled={generating}
            onClick={() => onOpenChange(false)}
          >
            {t('Cancel')}
          </Button>
          <Button disabled={generating} onClick={submit}>
            {t('Generate {{n}} code(s)', { n: total })}
          </Button>
        </>
      }
    >
      <div className='space-y-4'>
        {fields.map((field) => (
          <div key={field.id} className='space-y-1.5'>
            <Label htmlFor={field.id}>{field.label}</Label>
            <Input
              id={field.id}
              type='number'
              inputMode='numeric'
              min={field.min}
              max={field.max}
              placeholder={field.placeholder}
              value={field.value}
              disabled={generating}
              onChange={(e) => field.onChange(e.target.value)}
            />
            <p className='text-muted-foreground text-xs'>{field.hint}</p>
          </div>
        ))}
      </div>
    </EditorSheet>
  )
}
