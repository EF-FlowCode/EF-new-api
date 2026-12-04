import { useState } from 'react'
import { ReceiptText } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { useIsStaff } from '@/hooks/use-admin'
import { Button } from '@/components/ui/button'
import { SectionPageLayout } from '@/components/layout'
import { InvoiceTicketDialog } from '@/features/tickets/components/invoice-ticket-dialog'
import { TopupHistoryTable } from './components/topup-history-table'

export function TopupHistory() {
  const { t } = useTranslation()
  const staff = useIsStaff()
  const [invoiceDialogOpen, setInvoiceDialogOpen] = useState(false)

  return (
    <>
      <SectionPageLayout>
        <SectionPageLayout.Title>{t('Topup History')}</SectionPageLayout.Title>
        <SectionPageLayout.Description>
          {staff ? t("All users' topup orders") : t('Your past topup orders')}
        </SectionPageLayout.Description>
        <SectionPageLayout.Actions>
          {/* 开票入口对所有角色开放：弹窗里只拉当前用户自己的可开票订单，
              站长本人开票走的也是这条路 */}
          <Button
            type='button'
            size='sm'
            onClick={() => setInvoiceDialogOpen(true)}
          >
            <ReceiptText className='h-4 w-4' />
            {t('Request invoice')}
          </Button>
        </SectionPageLayout.Actions>
        <SectionPageLayout.Content>
          <TopupHistoryTable />
        </SectionPageLayout.Content>
      </SectionPageLayout>

      <InvoiceTicketDialog
        open={invoiceDialogOpen}
        onOpenChange={setInvoiceDialogOpen}
      />
    </>
  )
}
