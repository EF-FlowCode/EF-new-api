import { useTranslation } from 'react-i18next'
import { formatTimestampToDate } from '@/lib/format'
import { cn } from '@/lib/utils'
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import type { AuditLog, AuditScope } from '../api'
import {
  auditActionLabel,
  auditAuthMethodLabel,
  auditCategoryLabel,
  auditSelfActionLabel,
  describeDevice,
  loginMethodLabel,
} from '../lib/audit-labels'

function DetailRow(props: { label: string; value: string; mono?: boolean }) {
  return (
    <div className='grid grid-cols-[minmax(5rem,8rem)_minmax(0,1fr)] gap-3 text-sm'>
      <dt className='text-muted-foreground'>{props.label}</dt>
      <dd
        className={cn(
          'min-w-0 wrap-anywhere',
          props.mono && 'font-mono text-xs leading-5'
        )}
      >
        {props.value || '—'}
      </dd>
    </div>
  )
}

type AuditLogDetailsDialogProps = {
  log: AuditLog | null
  /** self：只留时间、动作、结果、IP、设备；技术字段只在管理端显示 */
  scope: AuditScope
  onOpenChange: (open: boolean) => void
}

export function AuditLogDetailsDialog({
  log,
  scope,
  onOpenChange,
}: AuditLogDetailsDialogProps) {
  const { t } = useTranslation()
  if (!log) return null
  const self = scope === 'self'

  return (
    <Dialog open onOpenChange={onOpenChange}>
      <DialogContent
        aria-describedby={undefined}
        className={cn(
          'max-h-[85vh] overflow-y-auto',
          self ? 'sm:max-w-md' : 'sm:max-w-2xl'
        )}
      >
        <DialogHeader>
          <DialogTitle className='pe-6 text-start'>
            {self ? auditSelfActionLabel(log, t) : auditActionLabel(log, t)}
          </DialogTitle>
        </DialogHeader>
        <dl className='space-y-2'>
          <DetailRow
            label={t('Time')}
            value={formatTimestampToDate(log.created_at)}
          />
          {self ? (
            <>
              <DetailRow
                label={t('Result')}
                value={log.success ? t('Success') : t('Failed')}
              />
              <DetailRow label='IP' value={log.ip} />
              <DetailRow
                label={t('Device')}
                value={describeDevice(log.user_agent)}
              />
            </>
          ) : (
            <AdminDetails log={log} />
          )}
        </dl>
      </DialogContent>
    </Dialog>
  )
}

function AdminDetails({ log }: { log: AuditLog }) {
  const { t } = useTranslation()
  const params = log.other?.op?.params
  const admin = log.other?.admin_info
  const request = log.other?.audit_info
  return (
    <>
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
      <DetailRow mono label='IP' value={log.ip} />
      <DetailRow
        mono
        label={t('Request')}
        value={`${log.method} ${log.route}`.trim()}
      />
      <DetailRow mono label={t('Request ID')} value={log.request_id} />
      {log.token_ref && (
        <DetailRow mono label={t('Token reference')} value={log.token_ref} />
      )}
      <DetailRow mono label='User-Agent' value={log.user_agent} />
      {admin && (
        <DetailRow
          label={t('Operator')}
          value={`${admin.admin_username || '—'} (#${admin.admin_id ?? 0})`}
        />
      )}
      {request?.params && Object.keys(request.params).length > 0 && (
        <DetailRow
          mono
          label={t('Route parameters')}
          value={JSON.stringify(request.params)}
        />
      )}
      {params && Object.keys(params).length > 0 && (
        <DetailRow mono label={t('Details')} value={JSON.stringify(params)} />
      )}
    </>
  )
}
