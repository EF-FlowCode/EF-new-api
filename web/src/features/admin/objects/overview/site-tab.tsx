// eflow: 站点总览标签 — /admin/overview/site
// 全站近 24 小时的用量和性能；管理员自己的余额、充值只在用户端总览。
import { useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { Coins, Hash, Layers, Users } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { unwrapApiResult } from '@/lib/api'
import { numberStat, quotaStat } from '@/lib/stat-value'
import { computeTimeRange, getRollingDateRange } from '@/lib/time'
import { Button } from '@/components/ui/button'
import { StatGroup } from '@/components/stat-group'
import { getUserQuotaDataByUsers } from '@/features/dashboard/api'
import { PerformanceHealthPanel } from '@/features/dashboard/components/overview/performance-health-panel'
import { calculateDashboardStats } from '@/features/dashboard/lib'

export default function OverviewSiteTab() {
  const { t, i18n } = useTranslation()
  const usage = useQuery({
    queryKey: ['admin-site-usage-24h'],
    queryFn: async () => {
      const { start, end } = getRollingDateRange(1)
      const result = await getUserQuotaDataByUsers(
        computeTimeRange(1, start, end)
      )
      return unwrapApiResult(result, 'Failed to load') ?? []
    },
    staleTime: 60_000,
    retry: false,
    meta: { handlesServerError: true },
  })
  const data = usage.data ?? []
  const stats = calculateDashboardStats(data)
  const activeUsers = new Set(data.map((item) => item.username)).size
  const locale = i18n.language

  return (
    <div className='space-y-4'>
      <div className='flex flex-wrap items-center justify-between gap-2'>
        <h2 className='text-sm font-medium'>
          {t('Site usage in the last 24 hours')}
        </h2>
        <Button variant='outline' size='sm' asChild>
          <Link
            to='/admin/$object/$tab'
            params={{ object: 'overview', tab: 'analytics' }}
          >
            {t('Data analytics')}
          </Link>
        </Button>
      </div>
      <StatGroup
        aria-label={t('Site usage in the last 24 hours')}
        loading={usage.isPending}
        error={usage.isError}
        onRetry={() => void usage.refetch()}
        retrying={usage.isFetching}
        items={[
          {
            key: 'quota',
            label: t('Total Quota'),
            icon: Coins,
            value: quotaStat(stats.totalQuota, locale),
          },
          {
            key: 'requests',
            label: t('Requests'),
            icon: Hash,
            value: numberStat(stats.totalCount, locale),
          },
          {
            key: 'tokens',
            label: t('Total Tokens'),
            icon: Layers,
            value: numberStat(stats.totalTokens, locale),
          },
          {
            key: 'users',
            label: t('Active users'),
            icon: Users,
            value: numberStat(activeUsers, locale),
          },
        ]}
      />
      <PerformanceHealthPanel isAdmin />
    </div>
  )
}
