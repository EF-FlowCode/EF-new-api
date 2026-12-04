import { type ColumnDef } from '@tanstack/react-table'
import { useTranslation } from 'react-i18next'
import { formatTimestampToDate } from '@/lib/format'
import { Badge } from '@/components/ui/badge'
import { DecisionBadge } from '../../lib/shared'
import { riskScopeLabel } from '../../lib/shared-utils'
import type { RiskIncident } from '../../types'

/** scope / action 两列的 id 同时是工具栏下拉筛选挂靠的列 */
export function useIncidentsColumns(): ColumnDef<RiskIncident>[] {
  const { t } = useTranslation()

  return [
    {
      accessorKey: 'created_at',
      header: t('Time'),
      meta: { label: t('Time'), className: 'w-44' },
      cell: ({ row }) => (
        <span className='text-muted-foreground text-xs'>
          {formatTimestampToDate(row.original.created_at)}
        </span>
      ),
    },
    {
      id: 'scope',
      accessorFn: (incident) => incident.subject_type,
      header: t('Scope'),
      meta: { label: t('Scope'), className: 'w-20' },
      cell: ({ row }) => (
        <span className='text-xs whitespace-nowrap'>
          {t(riskScopeLabel(row.original.subject_type))}
        </span>
      ),
    },
    {
      accessorKey: 'subject_id',
      header: t('Identifier'),
      meta: { label: t('Identifier'), mobileTitle: true },
      cell: ({ row }) => (
        <span className='font-mono text-xs break-all'>
          {row.original.subject_id}
        </span>
      ),
      enableHiding: false,
    },
    {
      id: 'rule',
      accessorFn: (incident) => incident.rule_name,
      header: t('Rule'),
      meta: { label: t('Rule') },
      cell: ({ row }) =>
        row.original.rule_name ? (
          <span className='text-sm'>{row.original.rule_name}</span>
        ) : (
          <Badge variant='outline' className='font-normal'>
            {t('Manual')}
          </Badge>
        ),
    },
    {
      id: 'action',
      accessorFn: (incident) => incident.decision,
      header: t('Decision'),
      meta: { label: t('Decision'), className: 'w-20', mobileBadge: true },
      cell: ({ row }) => <DecisionBadge decision={row.original.decision} />,
    },
    {
      accessorKey: 'reason',
      header: t('Reason'),
      meta: { label: t('Reason') },
      cell: ({ row }) => (
        <span className='text-muted-foreground text-xs'>
          {row.original.reason || '—'}
        </span>
      ),
    },
  ]
}
