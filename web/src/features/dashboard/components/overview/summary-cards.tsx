import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import {
  Activity,
  CreditCard,
  History,
  RefreshCw,
  RotateCcw,
  TrendingUp,
  Wallet,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { useAuthStore } from '@/stores/auth-store'
import { useSystemConfigStore } from '@/stores/system-config-store'
import { numberStat, quotaStat } from '@/lib/stat-value'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import { StatGroup } from '@/components/stat-group'
import { getAccountSummary } from '../../api'
import { PersonalRefundDialog } from './personal-refund-dialog'

export function SummaryCards() {
  const { t, i18n } = useTranslation()
  // 货币设置变化时重新渲染金额
  useSystemConfigStore((state) => state.config.currency)
  const userId = useAuthStore((state) => state.auth.user?.id)
  const [historyOpen, setHistoryOpen] = useState(false)
  const summary = useQuery({
    queryKey: ['account-summary', userId],
    meta: { handlesServerError: true },
    queryFn: ({ signal }) => getAccountSummary(signal),
    enabled: !!userId,
    staleTime: 15_000,
    retry: false,
  })
  const data = summary.data
  const locale = i18n.language

  return (
    <section
      aria-label={t('Account summary')}
      className='flex min-w-0 flex-col gap-3'
    >
      <div className='flex flex-wrap items-center justify-between gap-2'>
        <h2 className='text-sm font-medium'>{t('Account summary')}</h2>
        <div className='flex flex-wrap items-center gap-2'>
          <Button
            variant='ghost'
            size='icon-sm'
            aria-label={t('Refresh account summary')}
            title={t('Refresh account summary')}
            disabled={summary.isFetching}
            onClick={() => void summary.refetch()}
          >
            <RefreshCw className={cn(summary.isFetching && 'animate-spin')} />
          </Button>
          <Button
            variant='outline'
            size='sm'
            onClick={() => setHistoryOpen(true)}
          >
            <History data-icon='inline-start' />
            {t('Refunds and returns')}
          </Button>
          <Button size='sm' asChild>
            <Link to='/wallet'>
              <CreditCard data-icon='inline-start' />
              {t('Recharge')}
            </Link>
          </Button>
        </div>
      </div>
      <StatGroup
        aria-label={t('Account summary')}
        loading={summary.isPending}
        error={summary.isError && !data}
        errorMessage={t('Failed to load account summary')}
        onRetry={() => void summary.refetch()}
        retrying={summary.isFetching}
        items={[
          {
            key: 'balance',
            label: t('Current Balance'),
            icon: Wallet,
            value: quotaStat(data?.quota, locale),
          },
          {
            key: 'usage',
            label: t('Net consumption'),
            icon: TrendingUp,
            value: quotaStat(data?.net_used_quota, locale),
            hint: t('Settled consumption: {{amount}}', {
              amount: quotaStat(data?.used_quota, locale).text,
            }),
          },
          {
            key: 'refunds',
            label: t('Consumption returned'),
            icon: RotateCcw,
            value: quotaStat(data?.refunded_quota, locale),
            hint: t('Credited to your balance'),
          },
          {
            key: 'requests',
            label: t('Request Count'),
            icon: Activity,
            value: numberStat(data?.request_count, locale),
          },
        ]}
      />
      {summary.isError && data && (
        <p role='alert' className='text-destructive text-sm'>
          {t('Failed to load account summary')}{' '}
          {t('Showing the last successful update')}
        </p>
      )}
      <p className='text-muted-foreground text-xs leading-5'>
        {t(
          'Net consumption equals settled consumption minus consumption returns. Returns are already included in your balance. Automatic task refunds are already deducted from settled consumption.'
        )}
      </p>
      <PersonalRefundDialog open={historyOpen} onOpenChange={setHistoryOpen} />
    </section>
  )
}
