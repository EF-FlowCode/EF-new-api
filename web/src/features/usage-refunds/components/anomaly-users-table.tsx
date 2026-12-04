// eflow: 异常计费按用户汇总表——纯展示，点「查看明细」下钻到该用户的明细。
import { useMemo } from 'react'
import type { ColumnDef } from '@tanstack/react-table'
import { useTranslation } from 'react-i18next'
import { formatLogQuota } from '@/lib/format'
import { Button } from '@/components/ui/button'
import { anomalyLabels } from '../lib/refund-labels'
import type { BillingAnomalyUser } from '../lib/refunds'
import { LocalDataTable } from './local-data-table'

type AnomalyUsersTableProps = {
  users: BillingAnomalyUser[]
  loading: boolean
  onDrill: (userID: number) => void
}

export function AnomalyUsersTable({
  users,
  loading,
  onDrill,
}: AnomalyUsersTableProps) {
  const { t } = useTranslation()

  const columns = useMemo<ColumnDef<BillingAnomalyUser>[]>(
    () => [
      {
        id: 'user',
        header: () => t('User'),
        meta: { className: 'break-all whitespace-normal' },
        cell: ({ row }) =>
          `${row.original.username} (#${row.original.user_id})`,
      },
      {
        id: 'count',
        header: () => t('Count'),
        cell: ({ row }) => row.original.count,
      },
      ...Object.entries(anomalyLabels).map(
        ([value, label]): ColumnDef<BillingAnomalyUser> => ({
          id: `anomaly-${value}`,
          header: () => t(label),
          cell: ({ row }) => row.original.by_anomaly[value] ?? 0,
        })
      ),
      {
        id: 'quota',
        header: () => t('Charged'),
        cell: ({ row }) => formatLogQuota(row.original.quota),
      },
      {
        id: 'refunded_quota',
        header: () => t('Returned'),
        cell: ({ row }) =>
          row.original.refunded_quota
            ? formatLogQuota(row.original.refunded_quota)
            : '-',
      },
      {
        id: 'actions',
        header: () => null,
        cell: ({ row }) => (
          <Button
            variant='ghost'
            size='sm'
            onClick={() => onDrill(row.original.user_id)}
          >
            {t('View details')}
          </Button>
        ),
      },
    ],
    [onDrill, t]
  )

  return (
    <LocalDataTable
      data={users}
      columns={columns}
      getRowId={(user) => String(user.user_id)}
      loading={loading}
      emptyTitle={t('No records found')}
      className='max-h-[32rem]'
    />
  )
}
