// eflow: 数据分析标签 — /admin/overview/analytics（全站模型调用；?view=users 为用户消费统计）
import { useNavigate, useSearch } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'
import { Segmented } from '@/components/segmented'
import {
  ModelAnalyticsContent,
  ModelAnalyticsControls,
  useModelAnalytics,
} from '@/features/dashboard/components/models/model-analytics'
import { UserCharts } from '@/features/dashboard/components/users/user-charts'

type View = 'models' | 'users'

export default function OverviewAnalyticsTab() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const search = useSearch({ strict: false }) as { view?: string }
  const view: View = search.view === 'users' ? 'users' : 'models'

  return (
    <div className='space-y-4'>
      <Segmented<View>
        aria-label={t('Data analytics')}
        value={view}
        options={[
          { value: 'models', label: t('Model Call Analytics') },
          { value: 'users', label: t('User Analytics') },
        ]}
        onChange={(next) =>
          void navigate({
            to: '.',
            search: (previous: Record<string, unknown>) => ({
              ...previous,
              view: next === 'users' ? 'users' : undefined,
            }),
          })
        }
      />
      {view === 'users' ? <UserCharts /> : <SiteModelAnalytics />}
    </div>
  )
}

function SiteModelAnalytics() {
  const state = useModelAnalytics({ siteWide: true })
  return (
    <div className='space-y-4'>
      <ModelAnalyticsControls state={state} />
      <ModelAnalyticsContent state={state} />
    </div>
  )
}
