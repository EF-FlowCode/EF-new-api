import { useState } from 'react'
import { type Table } from '@tanstack/react-table'
import { FileDown, XCircle } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { DataTableBulkActions } from '@/components/data-table'
import { batchAdminUpdateTicketStatus, exportTicketInvoices } from '../api'
import { TICKET_STATUS, type Ticket } from '../types'

const MAX_INVOICE_EXPORT = 500

type TicketsBulkActionsProps = {
  table: Table<Ticket>
  /** 管理员及以上才能导出发票 */
  canExport: boolean
  /** 当前按「发票」类型筛选时才出现导出按钮 */
  invoiceView: boolean
  /** 列表正在请求时暂不允许导出 */
  isFetching: boolean
  /** 批量关闭成功后刷新列表 */
  onClosed: () => Promise<void>
}

/**
 * 全部已选工单的 id。选择翻页后保留，行模型里只有当前页，
 * 所以直接读 rowSelection 的 key（getRowId 用的是工单 id）。
 */
function getSelectedTicketIds(table: Table<Ticket>): number[] {
  return Object.entries(table.getState().rowSelection)
    .filter(([, selected]) => selected)
    .map(([id]) => Number(id))
    .filter((id) => Number.isInteger(id) && id > 0)
}

function downloadBlob(blob: Blob, filename: string) {
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = filename
  document.body.appendChild(link)
  link.click()
  link.remove()
  setTimeout(() => URL.revokeObjectURL(url), 1000)
}

/** 工单批量操作：导出已选发票、批量关闭。对跨页选中的全部工单生效。 */
export function TicketsBulkActions(props: TicketsBulkActionsProps) {
  const { table, canExport, invoiceView, isFetching, onClosed } = props
  const { t } = useTranslation()
  const [exporting, setExporting] = useState(false)
  const [closing, setClosing] = useState(false)
  const [confirmCloseOpen, setConfirmCloseOpen] = useState(false)
  const selectedIds = getSelectedTicketIds(table)

  const handleExport = async () => {
    if (exporting || !canExport || selectedIds.length === 0) return
    if (selectedIds.length > MAX_INVOICE_EXPORT) {
      toast.error(t('Select between 1 and 500 invoice tickets'))
      return
    }
    setExporting(true)
    try {
      const { blob, filename } = await exportTicketInvoices(selectedIds)
      downloadBlob(blob, filename)
    } catch (error) {
      toast.error(
        t(error instanceof Error ? error.message : 'Failed to export invoices')
      )
    } finally {
      setExporting(false)
    }
  }

  const handleClose = async () => {
    if (closing || selectedIds.length === 0) return
    setClosing(true)
    try {
      const result = await batchAdminUpdateTicketStatus(
        selectedIds,
        TICKET_STATUS.CLOSED
      )
      if (result.failed > 0) {
        toast.warning(
          t('Closed {{ok}}, {{fail}} failed', {
            ok: result.updated,
            fail: result.failed,
          })
        )
      } else {
        toast.success(t('Closed {{ok}} tickets', { ok: result.updated }))
      }
      table.resetRowSelection()
      await onClosed()
    } catch (error) {
      toast.error(
        error instanceof Error
          ? error.message
          : t('Failed to update ticket status')
      )
    } finally {
      setClosing(false)
      setConfirmCloseOpen(false)
    }
  }

  return (
    <>
      <DataTableBulkActions
        table={table}
        entityName={t('Ticket')}
        selectedCount={selectedIds.length}
      >
        {canExport && invoiceView && (
          <Button
            size='sm'
            variant='outline'
            className='h-8'
            disabled={exporting || closing || isFetching}
            aria-label={t('Export selected invoices')}
            onClick={() => void handleExport()}
          >
            <FileDown className='size-3.5' />
            <span className='hidden sm:inline'>
              {exporting
                ? t('Exporting invoices...')
                : t('Export selected invoices')}
            </span>
          </Button>
        )}
        <Button
          size='sm'
          variant='destructive'
          className='h-8'
          disabled={closing}
          aria-label={t('Mark as closed')}
          onClick={() => setConfirmCloseOpen(true)}
        >
          <XCircle className='size-3.5' />
          <span className='hidden sm:inline'>{t('Mark as closed')}</span>
        </Button>
      </DataTableBulkActions>

      <ConfirmDialog
        destructive
        open={confirmCloseOpen}
        onOpenChange={(open) => {
          if (!closing) setConfirmCloseOpen(open)
        }}
        title={t('Mark as closed')}
        desc={t('Close {{n}} selected tickets? This will notify their users.', {
          n: selectedIds.length,
        })}
        confirmText={t('Mark as closed')}
        isLoading={closing}
        handleConfirm={() => void handleClose()}
      />
    </>
  )
}
