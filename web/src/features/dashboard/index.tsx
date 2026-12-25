import { useParams } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'
import { cn } from '@/lib/utils'
import { useStatus } from '@/hooks/use-status'
import { SectionPageLayout } from '@/components/layout'
import {
  ModelAnalyticsContent,
  ModelAnalyticsControls,
  useModelAnalytics,
} from './components/models/model-analytics'
import { AnnouncementsPanel } from './components/overview/announcements-panel'
import { ApiInfoPanel } from './components/overview/api-info-panel'
import { FAQPanel } from './components/overview/faq-panel'
import { PerformanceHealthPanel } from './components/overview/performance-health-panel'
import { SummaryCards } from './components/overview/summary-cards'
import { UptimePanel } from './components/overview/uptime-panel'

/**
 * eflow: 用户端数据看板，只显示当前登录人自己的数据。
 * 全站数据在 /admin/overview/*（features/admin/objects/overview）。
 */
export function Dashboard() {
  const params = useParams({ strict: false }) as { section?: string }
  return params.section === 'models' ? <ModelAnalyticsPage /> : <OverviewPage />
}

function ModelAnalyticsPage() {
  const { t } = useTranslation()
  const state = useModelAnalytics({ siteWide: false })
  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>
        {t('Model Call Analytics')}
      </SectionPageLayout.Title>
      <SectionPageLayout.Actions>
        <ModelAnalyticsControls state={state} />
      </SectionPageLayout.Actions>
      <SectionPageLayout.Content>
        <ModelAnalyticsContent state={state} />
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}

function OverviewPage() {
  const { t } = useTranslation()
  const { status } = useStatus()
  const panels = [
    { key: 'api', show: status?.api_info_enabled, node: <ApiInfoPanel /> },
    {
      key: 'announcements',
      show: status?.announcements_enabled,
      node: <AnnouncementsPanel />,
    },
    { key: 'faq', show: status?.faq_enabled, node: <FAQPanel /> },
    { key: 'uptime', show: status?.uptime_kuma_enabled, node: <UptimePanel /> },
    { key: 'health', show: true, node: <PerformanceHealthPanel /> },
  ].filter((panel) => panel.show === true)

  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>{t('Overview')}</SectionPageLayout.Title>
      <SectionPageLayout.Content>
        <div className='space-y-4'>
          <SummaryCards />
          <div className='grid gap-4 @3xl/content:grid-cols-2'>
            {panels.map((panel, index) => (
              <div
                key={panel.key}
                className={cn(
                  'min-w-0',
                  // 落单的最后一块占满整行
                  index === panels.length - 1 &&
                    panels.length % 2 === 1 &&
                    '@3xl/content:col-span-2'
                )}
              >
                {panel.node}
              </div>
            ))}
          </div>
        </div>
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
