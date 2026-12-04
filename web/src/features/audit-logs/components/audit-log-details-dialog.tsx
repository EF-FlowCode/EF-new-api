import { useTranslation } from 'react-i18next'
import { formatTimestampToDate } from '@/lib/format'
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import type { AuditLog } from '../api'
import {
  auditActionLabel,
  auditAuthMethodLabel,
  auditCategoryLabel,
  loginMethodLabel,
} from '../lib/audit-labels'

function DetailRow({ label, value }: { label: string; value: string }) {
  return (
    <div className='grid grid-cols-[8rem_1fr] gap-3 text-sm'>
      <div className='text-muted-foreground'>{label}</div>
      <div className='min-w-0 font-mono text-xs break-all'>{value || '—'}</div>
    </div>
  )
}

type AuditLogDetailsDialogProps = {
  log: AuditLog | null
  onOpenChange: (open: boolean) => void
}

export function AuditLogDetailsDialog({
  log,
  onOpenChange,
}: AuditLogDetailsDialogProps) {
  const { t } = useTranslation()
  if (!log) return null
  const params = log.other?.op?.params
  const admin = log.other?.admin_info
  const request = log.other?.audit_info
  return (
    <Dialog open onOpenChange={onOpenChange}>
      <DialogContent className='max-h-[85vh] overflow-y-auto sm:max-w-2xl'>
        <DialogHeader>
          <DialogTitle>{auditActionLabel(log, t)}</DialogTitle>
        </DialogHeader>
        <div className='space-y-2'>
          <DetailRow
            label={t('Time')}
            value={formatTimestampToDate(log.created_at)}
          />
          <DetailRow
            label={t('User')}
            value={`${log.username || '—'} (#${log.user_id})`}
          />
          <DetailRow
            label={t('Category')}
            value={auditCategoryLabel(log.category, t)}
          />
          <DetailRow
            label={t('Result')}
            value={`${log.success ? t('Success') : t('Failed')} · HTTP ${log.status}`}
          />
          <DetailRow
            label={t('Authentication')}
            value={auditAuthMethodLabel(log.auth_method, t)}
          />
          {log.other?.login_method && (
            <DetailRow
              label={t('Sign-in method')}
              value={loginMethodLabel(log.other.login_method, t)}
            />
          )}
          <DetailRow label='IP' value={log.ip} />
          <DetailRow
            label={t('Request')}
            value={`${log.method} ${log.route}`.trim()}
          />
          <DetailRow label={t('Request ID')} value={log.request_id} />
          {log.token_ref && (
            <DetailRow label={t('Token reference')} value={log.token_ref} />
          )}
          <DetailRow label='User-Agent' value={log.user_agent} />
          {admin && (
            <DetailRow
              label={t('Operator')}
              value={`${admin.admin_username || '—'} (#${admin.admin_id ?? 0})`}
            />
          )}
          {request?.params && Object.keys(request.params).length > 0 && (
            <DetailRow
              label={t('Route parameters')}
              value={JSON.stringify(request.params)}
            />
          )}
          {params && Object.keys(params).length > 0 && (
            <DetailRow label={t('Details')} value={JSON.stringify(params)} />
          )}
        </div>
      </DialogContent>
    </Dialog>
  )
}
