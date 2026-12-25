import { useNavigate, useSearch } from '@tanstack/react-router'
import { ReceiptText } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { useStaffView } from '@/hooks/use-admin-view'
import { Button } from '@/components/ui/button'
import { SectionPageLayout } from '@/components/layout'
import { InvoiceTicketSheet } from '@/features/tickets/components/invoice-ticket-sheet'
import { TopupHistoryTable } from './components/topup-history-table'

// eflow: /admin/finance/orders 看全部用户的订单；/topup-history 只看自己的，开票也只在这里。
// 开票面板的开关写在网址里（?invoice=true），工单页可以直接链接过来。
export function TopupHistory() {
  const { t } = useTranslation()
  const staff = useStaffView()
  const search = useSearch({ strict: false }) as { invoice?: boolean }
  const navigate = useNavigate()
  const setInvoiceOpen = (open: boolean) =>
    void navigate({
      to: '.',
      replace: !open,
      search: (previous) => ({ ...previous, invoice: open || undefined }),
    })

  return (
    <>
      <SectionPageLayout>
        <SectionPageLayout.Title>{t('Topup History')}</SectionPageLayout.Title>
        {!staff && (
          <SectionPageLayout.Actions>
            <Button
              type='button'
              variant='outline'
              size='sm'
              onClick={() => setInvoiceOpen(true)}
            >
              <ReceiptText className='h-4 w-4' />
              {t('Request invoice')}
            </Button>
          </SectionPageLayout.Actions>
        )}
        <SectionPageLayout.Content>
          <TopupHistoryTable />
        </SectionPageLayout.Content>
      </SectionPageLayout>

      {!staff && (
        <InvoiceTicketSheet
          open={search.invoice === true}
          onOpenChange={setInvoiceOpen}
        />
      )}
    </>
  )
}
