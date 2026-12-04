import { useTranslation } from 'react-i18next'
import { Skeleton } from '@/components/ui/skeleton'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { useRiskView } from '../../lib/use-risk-view'
import { useModerationConfig, useModerationSummary } from '../../queries'
import { ModerationConfigForm } from './moderation-config-form'
import { ModerationDebugPanel } from './moderation-debug-panel'
import { ModerationIncidentsTable } from './moderation-incidents-table'
import { ModerationOverviewCards } from './moderation-overview'
import { ModerationRulesPanel } from './moderation-rules-panel'

/** 内容审核：概览卡片 + 配置 / 规则 / 事件 / 调试四个视图 */
export function ModerationTab() {
  const { t } = useTranslation()
  const summary = useModerationSummary()
  const configQuery = useModerationConfig()
  const [view, setView] = useRiskView('moderation')

  const reload = () => {
    // 配置只取一次；上次没取到时借刷新再试，取到之后不再覆盖表单
    if (!configQuery.data && !configQuery.isFetching) void configQuery.refetch()
    void summary.refetch()
  }

  return (
    <div className='space-y-5'>
      <ModerationOverviewCards
        overview={summary.data?.overview ?? {}}
        queueStats={summary.data?.queueStats ?? {}}
      />

      <Tabs value={view} onValueChange={setView} className='space-y-4'>
        <TabsList>
          <TabsTrigger value='config'>{t('Configuration')}</TabsTrigger>
          <TabsTrigger value='rules'>{t('Rules')}</TabsTrigger>
          <TabsTrigger value='incidents'>{t('Incidents')}</TabsTrigger>
          <TabsTrigger value='debug'>{t('Debug')}</TabsTrigger>
        </TabsList>

        {/* 配置表单和调试面板里有未保存的输入，切换视图后要保留：常驻挂载、不可见时只隐藏 */}
        <TabsContent
          value='config'
          forceMount
          className='data-[state=inactive]:hidden'
        >
          {configQuery.data ? (
            <ModerationConfigForm initialConfig={configQuery.data} />
          ) : (
            <Skeleton className='h-48 w-full' />
          )}
        </TabsContent>
        <TabsContent value='rules'>
          <ModerationRulesPanel
            rules={summary.data?.rules ?? []}
            categories={summary.data?.categories ?? []}
            onReload={reload}
          />
        </TabsContent>
        <TabsContent value='incidents'>
          <ModerationIncidentsTable enabled={view === 'incidents'} />
        </TabsContent>
        <TabsContent
          value='debug'
          forceMount
          className='data-[state=inactive]:hidden'
        >
          <ModerationDebugPanel />
        </TabsContent>
      </Tabs>
    </div>
  )
}
