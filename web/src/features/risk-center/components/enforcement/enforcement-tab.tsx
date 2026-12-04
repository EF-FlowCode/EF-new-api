import { useTranslation } from 'react-i18next'
import { Button } from '@/components/ui/button'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { useRiskView } from '../../lib/use-risk-view'
import { useEnforcementSummary } from '../../queries'
import { EnforcementConfigForm } from './enforcement-config-form'
import { EnforcementCountersTable } from './enforcement-counters-table'
import { EnforcementIncidentsTable } from './enforcement-incidents-table'
import { EnforcementOverviewCards } from './enforcement-overview'

/** 执行：概览卡片 + 配置 / 计数 / 事件三个视图 */
export function EnforcementTab() {
  const { t } = useTranslation()
  const summary = useEnforcementSummary()
  const [view, setView] = useRiskView('enforcement')

  return (
    <div className='space-y-5'>
      <EnforcementOverviewCards overview={summary.data?.overview ?? {}} />

      <Tabs value={view} onValueChange={setView} className='space-y-4'>
        <TabsList>
          <TabsTrigger value='config'>{t('Configuration')}</TabsTrigger>
          <TabsTrigger value='counters'>{t('Counters')}</TabsTrigger>
          <TabsTrigger value='incidents'>{t('Incidents')}</TabsTrigger>
        </TabsList>

        {/* 配置表单里有未保存的输入，切换视图后要保留：常驻挂载、不可见时只隐藏 */}
        <TabsContent
          value='config'
          forceMount
          className='data-[state=inactive]:hidden'
        >
          {summary.data ? (
            <EnforcementConfigForm initialConfig={summary.data.config} />
          ) : (
            <Button variant='outline' onClick={() => void summary.refetch()}>
              {t('Refresh')}
            </Button>
          )}
        </TabsContent>
        <TabsContent value='counters'>
          <EnforcementCountersTable enabled={view === 'counters'} />
        </TabsContent>
        <TabsContent value='incidents'>
          <EnforcementIncidentsTable enabled={view === 'incidents'} />
        </TabsContent>
      </Tabs>
    </div>
  )
}
