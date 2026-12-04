import { useTranslation } from 'react-i18next'
import { ConfirmDialog } from '@/components/confirm-dialog'
import type { EnforcementCounter } from '../../types'
import { TargetSummary } from '../target-summary'

/** 计数表的行操作：解除自动封禁 / 重置命中计数 */
export type EnforcementRowAction = 'unban' | 'reset'

export type EnforcementActionTarget = {
  action: EnforcementRowAction
  counter: EnforcementCounter
}

type EnforcementActionDialogProps = {
  open: boolean
  /** 待确认的操作；关闭动画期间保留上一次的值，避免内容闪空 */
  target: EnforcementActionTarget | null
  isLoading: boolean
  onConfirm: (target: EnforcementActionTarget) => void
  onCancel: () => void
}

/** 解除封禁 / 重置计数前的确认：写清是哪个用户，以及操作后会发生什么 */
export function EnforcementActionDialog({
  open,
  target,
  isLoading,
  onConfirm,
  onCancel,
}: EnforcementActionDialogProps) {
  const { t } = useTranslation()
  const isUnban = target?.action === 'unban'
  const counter = target?.counter

  return (
    <ConfirmDialog
      open={open}
      onOpenChange={(next) => {
        if (!next && !isLoading) onCancel()
      }}
      title={
        isUnban ? t('Unban this user?') : t('Reset hit counters for this user?')
      }
      desc={
        <div className='space-y-3'>
          {counter && (
            <TargetSummary
              items={[
                { label: t('User'), value: counter.username || '—' },
                {
                  label: t('Identifier'),
                  value: <span className='font-mono'>{counter.id}</span>,
                },
                ...(counter.email
                  ? [{ label: t('Email'), value: counter.email }]
                  : []),
                {
                  label: t('Risk hits'),
                  value: counter.enforcement_hit_count_risk,
                },
                {
                  label: t('Moderation hits'),
                  value: counter.enforcement_hit_count_moderation,
                },
              ]}
            />
          )}
          <p>
            {isUnban
              ? t(
                  'The account is re-enabled right away and its risk and moderation hit counters are reset to zero, so counting starts over. The action is recorded in the enforcement incidents.'
                )
              : t(
                  'The risk and moderation hit counters and the counting window are cleared. The account status is not changed. The action is recorded in the enforcement incidents.'
                )}
          </p>
        </div>
      }
      confirmText={isUnban ? t('Unban') : t('Reset counter')}
      isLoading={isLoading}
      handleConfirm={() => {
        if (target) onConfirm(target)
      }}
    />
  )
}
