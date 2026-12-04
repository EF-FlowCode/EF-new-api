import { useTranslation } from 'react-i18next'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { useRiskView } from '../../lib/use-risk-view'
import { useDistributionSummary } from '../../queries'
import { DistributionOverview } from './distribution-overview'
import { IncidentsTable } from './incidents-table'
import { IpDetectPanel } from './ip-detect-panel'
import { RiskRulesPanel } from './risk-rules-panel'
import { SubjectsTable } from './subjects-table'

/** 分发检测：概览卡片 + 规则 / 主体 / 事件 / IP 检测四个视图 */
export function DistributionTab() {
  const { t } = useTranslation()
  const summary = useDistributionSummary()
  const reloadSummary = () => void summary.refetch()
  const [view, setView] = useRiskView('distribution')

  return (
    <div className='space-y-5'>
      <DistributionOverview
        overview={summary.data?.overview ?? {}}
        loading={summary.isPending}
      />

      <Tabs value={view} onValueChange={setView} className='space-y-4'>
        <TabsList>
          <TabsTrigger value='rules'>{t('Rules')}</TabsTrigger>
          <TabsTrigger value='subjects'>{t('Subjects')}</TabsTrigger>
          <TabsTrigger value='incidents'>{t('Incidents')}</TabsTrigger>
          <TabsTrigger value='detect'>{t('IP detection')}</TabsTrigger>
        </TabsList>

        <TabsContent value='rules'>
          <RiskRulesPanel
            rules={summary.data?.rules ?? []}
            groupOptions={(summary.data?.groups.items ?? []).map((g) => g.name)}
            onReload={reloadSummary}
          />
        </TabsContent>
        <TabsContent value='subjects'>
          <SubjectsTable
            enabled={view === 'subjects'}
            onChanged={reloadSummary}
          />
        </TabsContent>
        <TabsContent value='incidents'>
          <IncidentsTable enabled={view === 'incidents'} />
        </TabsContent>
        {/* 检测结果在切换视图后仍保留，所以常驻挂载、不可见时只隐藏 */}
        <TabsContent
          value='detect'
          forceMount
          className='data-[state=inactive]:hidden'
        >
          <IpDetectPanel />
        </TabsContent>
      </Tabs>
    </div>
  )
}
