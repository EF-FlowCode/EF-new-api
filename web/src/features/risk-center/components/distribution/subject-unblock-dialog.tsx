import { useTranslation } from 'react-i18next'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { riskScopeLabel } from '../../lib/shared-utils'
import type { RiskSubject } from '../../types'
import { TargetSummary } from '../target-summary'

type SubjectUnblockDialogProps = {
  open: boolean
  /** 待解封的主体；关闭动画期间保留上一次的值，避免内容闪空 */
  subject: RiskSubject | null
  isLoading: boolean
  onConfirm: (subject: RiskSubject) => void
  onCancel: () => void
}

/** 解除主体封禁前的确认：写清是哪个主体、哪个分组，以及解封后会发生什么 */
export function SubjectUnblockDialog({
  open,
  subject,
  isLoading,
  onConfirm,
  onCancel,
}: SubjectUnblockDialogProps) {
  const { t } = useTranslation()

  const tokenLabel = subject
    ? [subject.token_name, subject.token_masked_key].filter(Boolean).join(' · ')
    : ''

  return (
    <ConfirmDialog
      open={open}
      onOpenChange={(next) => {
        if (!next && !isLoading) onCancel()
      }}
      title={t('Unblock this subject?')}
      desc={
        <div className='space-y-3'>
          {subject && (
            <TargetSummary
              items={[
                {
                  label: t('Scope'),
                  value: t(riskScopeLabel(subject.subject_type)),
                },
                {
                  label: t('Identifier'),
                  value: (
                    <span className='font-mono'>{subject.subject_id}</span>
                  ),
                },
                ...(subject.subject_type === 'token'
                  ? [{ label: t('API key'), value: tokenLabel || '—' }]
                  : []),
                { label: t('User'), value: subject.username || '—' },
                { label: t('Group'), value: subject.group || '—' },
              ]}
            />
          )}
          <p>
            {t(
              'The block on this subject in this group is lifted right away and its requests are allowed again. The risk score is kept, so it will be blocked again if it keeps hitting rules. The action is recorded in the risk incidents.'
            )}
          </p>
        </div>
      }
      confirmText={t('Unblock')}
      isLoading={isLoading}
      handleConfirm={() => {
        if (subject) onConfirm(subject)
      }}
    />
  )
}
