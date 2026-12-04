import { useTranslation } from 'react-i18next'
import { StatusBadge, type StatusVariant } from '@/components/status-badge'
import type { InvitationCodeState } from '../lib'

const STATE_BADGE: Record<
  InvitationCodeState,
  { variant: StatusVariant; label: string }
> = {
  active: { variant: 'success', label: 'Active' },
  disabled: { variant: 'danger', label: 'Disabled' },
  expired: { variant: 'warning', label: 'Expired' },
  exhausted: { variant: 'violet', label: 'Exhausted' },
}

/** 邀请码状态徽标，管理端列表与「我的邀请码」共用 */
export function InvitationCodeStatusBadge({
  state,
}: {
  state: InvitationCodeState
}) {
  const { t } = useTranslation()
  const badge = STATE_BADGE[state]
  return (
    <StatusBadge
      variant={badge.variant}
      label={t(badge.label)}
      copyable={false}
    />
  )
}
