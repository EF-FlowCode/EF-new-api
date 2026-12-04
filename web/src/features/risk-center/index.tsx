import { getRouteApi } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { SectionPageLayout } from '@/components/layout'
import { DistributionTab } from './components/distribution/distribution-tab'
import { EnforcementTab } from './components/enforcement/enforcement-tab'
import { ModerationTab } from './components/moderation/moderation-tab'
import { resolveRiskTab, riskTabSearchValue } from './lib/tabs'

const route = getRouteApi('/_authenticated/risk-center/')

export function RiskCenter() {
  const { t } = useTranslation()
  // 当前标签写在 URL 的 tab 参数里；未激活的标签不挂载，也就不会发请求
  const tab = resolveRiskTab(
    route.useSearch({ select: (search) => search.tab })
  )
  const navigate = route.useNavigate()

  const handleTabChange = (next: string) => {
    void navigate({
      search: (previous) => ({
        ...previous,
        tab: riskTabSearchValue(next),
        // 内层视图各标签不通用，换标签时回到新标签的默认视图
        view: undefined,
      }),
    })
  }

  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>{t('Risk Center')}</SectionPageLayout.Title>
      <SectionPageLayout.Description>
        {t('Distribution detection, content moderation, and enforcement')}
      </SectionPageLayout.Description>
      <SectionPageLayout.Content>
        <Tabs value={tab} onValueChange={handleTabChange} className='space-y-4'>
          <TabsList>
            <TabsTrigger value='distribution'>
              {t('Distribution detection')}
            </TabsTrigger>
            <TabsTrigger value='moderation'>
              {t('Content moderation')}
            </TabsTrigger>
            <TabsTrigger value='enforcement'>{t('Enforcement')}</TabsTrigger>
          </TabsList>
          <TabsContent value='distribution'>
            <DistributionTab />
          </TabsContent>
          <TabsContent value='moderation'>
            <ModerationTab />
          </TabsContent>
          <TabsContent value='enforcement'>
            <EnforcementTab />
          </TabsContent>
        </Tabs>
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
