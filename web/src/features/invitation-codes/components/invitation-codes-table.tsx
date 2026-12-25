import { useSearch, useNavigate } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'
import { ServerDataTable, useServerTable } from '@/components/data-table'
import { fetchInvitationCodes } from '../api'
import { INVITATION_CODES_QUERY_KEY } from '../lib'
import type { InvitationCode } from '../types'
import { useInvitationCodesColumns } from './invitation-codes-columns'

// eflow: 宽松读取 search，兼容 /invitation-codes 与管理端引用。

export function InvitationCodesTable() {
  const { t } = useTranslation()
  const columns = useInvitationCodesColumns()

  // 写操作（新建 / 编辑 / 启停 / 删除 / 清理）成功后，各弹窗经
  // useInvitationCodes().refresh 作废 INVITATION_CODES_QUERY_KEY，这里自动重新取数
  const controller = useServerTable<InvitationCode>({
    queryKey: INVITATION_CODES_QUERY_KEY,
    queryFn: (params, signal) =>
      fetchInvitationCodes(
        {
          page: params.page,
          pageSize: params.pageSize,
          keyword: params.keyword,
        },
        signal
      ),
    columns,
    search: useSearch({ strict: false }),
    navigate: useNavigate() as never,
    defaultPageSize: 10,
    searchKey: 'filter',
    getRowId: (record) => String(record.id),
    errorMessage: t('Failed to load invitation codes'),
  })

  return (
    <ServerDataTable
      controller={controller}
      searchPlaceholder={t('Search name, code, creator or owner')}
      emptyTitle={t('No invitation codes')}
      showRefresh
    />
  )
}
