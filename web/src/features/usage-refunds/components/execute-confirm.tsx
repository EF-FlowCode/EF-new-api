// eflow: 执行确认区。只有仍是预览状态且有可返还记录的批次才显示；
// 必须先勾选确认（写明金额和条数），执行按钮才可点。
import { Loader2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { formatLogQuota } from '@/lib/format'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Label } from '@/components/ui/label'
import { canExecuteRefund } from '../lib/refund-selection'
import type { RefundView } from '../lib/refunds'

type ExecuteConfirmProps = {
  view: RefundView
  confirmed: boolean
  busy: boolean
  onConfirmedChange: (confirmed: boolean) => void
}

export function ExecuteConfirm({
  view,
  confirmed,
  busy,
  onConfirmedChange,
}: ExecuteConfirmProps) {
  const { t } = useTranslation()
  if (!canExecuteRefund(view)) return null
  return (
    <Label className='flex items-start gap-2'>
      <Checkbox
        checked={confirmed}
        disabled={busy}
        onCheckedChange={(value) => onConfirmedChange(value === true)}
      />
      {t('Confirm returning {{amount}} for {{count}} records', {
        amount: formatLogQuota(view.quota),
        count: view.count,
      })}
    </Label>
  )
}

type ExecuteButtonProps = {
  view: RefundView | null
  confirmed: boolean
  busy: boolean
  onExecute: () => void
}

export function ExecuteButton({
  view,
  confirmed,
  busy,
  onExecute,
}: ExecuteButtonProps) {
  const { t } = useTranslation()
  if (!canExecuteRefund(view)) return null
  return (
    <Button disabled={busy || !confirmed} onClick={onExecute}>
      {busy && <Loader2 className='animate-spin' />}
      {t('Return balance')}
    </Button>
  )
}
