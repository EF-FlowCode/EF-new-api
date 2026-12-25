import { useMemo, useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import {
  Activity,
  ChevronDown,
  RefreshCw,
  Search,
  Settings2,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { getRequestErrorMessage } from '@/lib/api'
import { numberStat } from '@/lib/stat-value'
import { cn } from '@/lib/utils'
import { useAdminView } from '@/hooks/use-admin-view'
import { Button } from '@/components/ui/button'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Skeleton } from '@/components/ui/skeleton'
import { DebouncedSearchInput, ListEmpty } from '@/components/data-table'
import { ErrorState } from '@/components/error-state'
import { InlineError } from '@/components/inline-error'
import { SectionPageLayout } from '@/components/layout'
import { StatGroup } from '@/components/stat-group'
import {
  MONITORING_QUERY_KEY,
  useMonitoringData,
} from '../hooks/use-monitoring-data'
import {
  compareGroups,
  groupSections,
  isAbnormalGroup,
  matchGroups,
  mergeAutoExpanded,
  summarizeGroups,
  type GroupMatch,
  type GroupSortMode,
} from '../lib/group-status'
import type { GroupSummary } from '../types'
import { GroupDetailPanel } from './group-detail-panel'
import { GroupRow } from './group-row'
import { ManageGroupsSheet } from './manage-groups-sheet'

const SORT_KEY = 'monitoring-sort-mode'

const SORT_OPTIONS: Array<{ value: GroupSortMode; labelKey: string }> = [
  { value: 'status', labelKey: 'By status' },
  { value: 'name', labelKey: 'By name' },
  { value: 'availability', labelKey: 'By availability' },
]

const NO_GROUPS: GroupSummary[] = []

function readSortMode(): GroupSortMode {
  try {
    const stored = localStorage.getItem(SORT_KEY)
    return (
      SORT_OPTIONS.find((option) => option.value === stored)?.value ?? 'status'
    )
  } catch {
    return 'status'
  }
}

function formatClock(ms: number): string {
  return new Date(ms).toLocaleTimeString([], {
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
    hour12: false,
  })
}

export function GroupMonitoringDashboard() {
  const { t, i18n } = useTranslation()
  const client = useQueryClient()
  const admin = useAdminView()
  const { groupsQuery, modelsQuery, refresh, refreshing } =
    useMonitoringData(admin)
  const groups = groupsQuery.data?.groups ?? NO_GROUPS
  const meta = groupsQuery.data?.meta

  const [keyword, setKeyword] = useState('')
  const [sortMode, setSortMode] = useState(readSortMode)
  const [detailName, setDetailName] = useState<string | null>(null)
  const [manageOpen, setManageOpen] = useState(false)
  const [closedCategories, setClosedCategories] = useState<
    Record<string, boolean>
  >({})
  // 用户手动展开 / 收起的分组；搜索时另记一份，清掉搜索后恢复原来的样子
  const [toggled, setToggled] = useState<Record<string, boolean>>({})
  const [searchToggled, setSearchToggled] = useState<Record<string, boolean>>(
    {}
  )
  const [autoExpanded, setAutoExpanded] = useState<ReadonlySet<string>>(
    () => new Set()
  )
  const nextAutoExpanded = mergeAutoExpanded(autoExpanded, groups)
  if (nextAutoExpanded !== autoExpanded) setAutoExpanded(nextAutoExpanded)

  const sections = useMemo(() => {
    const sorted = [...groups].sort((a, b) => compareGroups(a, b, sortMode))
    return groupSections(
      matchGroups(sorted, modelsQuery.data?.groups, keyword),
      meta?.categories ?? {},
      meta?.category_order ?? []
    )
  }, [groups, sortMode, modelsQuery.data, keyword, meta])

  const summary = summarizeGroups(groups)
  const detailGroup = groups.find((group) => group.group_name === detailName)
  const modelsFailed = modelsQuery.isError && !modelsQuery.data
  const showingStale =
    (groupsQuery.isError && groupsQuery.data != null) ||
    (modelsQuery.isError && modelsQuery.data != null)

  const changeKeyword = (value: string) => {
    setKeyword(value)
    setSearchToggled({})
  }

  const changeSort = (value: string) => {
    setSortMode(value as GroupSortMode)
    try {
      localStorage.setItem(SORT_KEY, value)
    } catch {
      /* ignore */
    }
  }

  const renderRow = (match: GroupMatch) => {
    const name = match.group.group_name
    const manual = keyword ? searchToggled : toggled
    const setManual = keyword ? setSearchToggled : setToggled
    const expanded = manual[name] ?? (match.modelHit || autoExpanded.has(name))
    return (
      <GroupRow
        key={name}
        match={match}
        modelsWindow={modelsQuery.data}
        modelsFailed={modelsFailed}
        admin={admin}
        expanded={expanded}
        onToggle={() => setManual((prev) => ({ ...prev, [name]: !expanded }))}
        onDetails={(group) => setDetailName(group.group_name)}
      />
    )
  }

  const renderList = () => {
    if (sections.length === 0) {
      return (
        <ListEmpty
          title={t('No groups or models match "{{keyword}}"', { keyword })}
          icon={<Search className='size-6' />}
        >
          <Button
            type='button'
            variant='outline'
            size='sm'
            onClick={() => changeKeyword('')}
          >
            {t('Clear search')}
          </Button>
        </ListEmpty>
      )
    }
    return sections.map(({ category, items }) => {
      const list = (
        <ul className='divide-y overflow-hidden rounded-lg border'>
          {items.map(renderRow)}
        </ul>
      )
      if (sections.length === 1) return <div key={category}>{list}</div>
      // 搜索时不折叠分类，否则命中的结果会被藏起来
      const open = keyword !== '' || !closedCategories[category]
      const abnormal = items.filter((item) => isAbnormalGroup(item.group))
      return (
        <section key={category} className='space-y-2'>
          <h2 className='text-sm font-medium'>
            <button
              type='button'
              aria-expanded={open}
              disabled={keyword !== ''}
              onClick={() =>
                setClosedCategories((prev) => ({ ...prev, [category]: open }))
              }
              className='focus-visible:ring-ring flex w-full items-center gap-2 rounded-sm py-1 text-start outline-none focus-visible:ring-2'
            >
              <ChevronDown
                className={cn(
                  'text-muted-foreground size-4 shrink-0 transition-transform',
                  !open && '-rotate-90'
                )}
                aria-hidden='true'
              />
              <span className='min-w-0 break-words'>
                {category || t('Uncategorized')}
              </span>
              <span className='text-muted-foreground text-xs font-normal tabular-nums'>
                {items.length}
              </span>
              {abnormal.length > 0 && (
                <span className='text-destructive text-xs font-normal'>
                  {t('{{count}} with issues', { count: abnormal.length })}
                </span>
              )}
            </button>
          </h2>
          {open && list}
        </section>
      )
    })
  }

  const renderContent = () => {
    if (groupsQuery.isPending) {
      return (
        <>
          <StatGroup
            loading
            items={[
              { key: 'issues', label: t('Groups with issues') },
              { key: 'normal', label: t('Normal groups') },
              { key: 'average', label: t('Avg availability') },
            ].map((item) => ({ ...item, value: { text: '' } }))}
          />
          <div className='space-y-3'>
            {[0, 1, 2, 3, 4].map((i) => (
              <Skeleton key={i} className='h-16 w-full' />
            ))}
          </div>
        </>
      )
    }
    if (!groupsQuery.data) {
      return (
        <ErrorState
          title={t('Failed to load monitoring data')}
          description={getRequestErrorMessage(groupsQuery.error, '')}
          onRetry={() => void groupsQuery.refetch()}
        />
      )
    }
    if (groups.length === 0) {
      return (
        <ListEmpty
          icon={<Activity className='size-6' />}
          title={t('No monitored groups')}
          description={
            admin
              ? t('Use Manage groups to choose which groups to monitor.')
              : t('No public monitoring groups are available right now.')
          }
        />
      )
    }
    return (
      <>
        <StatGroup
          aria-label={t('Group Monitoring')}
          items={[
            {
              key: 'issues',
              label: t('Groups with issues'),
              value: numberStat(summary.abnormal, i18n.language),
              valueClassName:
                summary.abnormal > 0 ? 'text-destructive' : undefined,
            },
            {
              key: 'normal',
              label: t('Normal groups'),
              value: numberStat(summary.normal, i18n.language),
            },
            {
              key: 'average',
              label: t('Avg availability'),
              value: {
                text:
                  summary.average == null
                    ? '—'
                    : `${summary.average.toFixed(1)}%`,
              },
            },
          ]}
          secondary={
            summary.noData > 0
              ? [
                  {
                    key: 'no-data',
                    label: t('Groups without recent requests'),
                    value: numberStat(summary.noData, i18n.language),
                  },
                ]
              : undefined
          }
        />

        <div className='flex flex-wrap items-center gap-2'>
          <DebouncedSearchInput
            value={keyword}
            onCommit={changeKeyword}
            delay={200}
            placeholder={t('Search groups or models')}
            className='h-9 min-w-0 flex-[1_1_12rem] @3xl/content:max-w-sm'
          />
          <Select value={sortMode} onValueChange={changeSort}>
            <SelectTrigger className='w-auto' aria-label={t('Sort method')}>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {SORT_OPTIONS.map((option) => (
                <SelectItem key={option.value} value={option.value}>
                  {t(option.labelKey)}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>

        {showingStale && (
          <InlineError
            message={t('Refresh failed; showing the last loaded data')}
          />
        )}
        {modelsFailed && (
          <InlineError
            message={t('Failed to load model monitoring data')}
            onRetry={() => void modelsQuery.refetch()}
            retrying={modelsQuery.isFetching}
          />
        )}

        {renderList()}

        <p className='text-muted-foreground text-xs'>
          {t(
            'Model metrics reflect requests in the last 24 hours and use a different basis from group availability. Gray means no samples.'
          )}
        </p>
      </>
    )
  }

  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>{t('Group Monitoring')}</SectionPageLayout.Title>
      <SectionPageLayout.Actions>
        {groupsQuery.dataUpdatedAt > 0 && (
          <span className='text-muted-foreground text-xs tabular-nums'>
            {t('Updated at {{time}}', {
              time: formatClock(groupsQuery.dataUpdatedAt),
            })}
          </span>
        )}
        <Button
          type='button'
          variant='outline'
          size='sm'
          onClick={() => void refresh()}
          disabled={refreshing}
        >
          <RefreshCw className={cn('size-3.5', refreshing && 'animate-spin')} />
          {t('Refresh')}
        </Button>
        {admin && (
          <Button
            type='button'
            variant='outline'
            size='sm'
            disabled={!meta}
            onClick={() => setManageOpen(true)}
          >
            <Settings2 className='size-3.5' />
            {t('Manage groups')}
          </Button>
        )}
      </SectionPageLayout.Actions>
      <SectionPageLayout.Content>
        <div className='monitoring-dashboard space-y-4'>{renderContent()}</div>
        {admin && detailGroup && (
          <GroupDetailPanel
            group={detailGroup}
            onClose={() => setDetailName(null)}
          />
        )}
        {admin && manageOpen && meta && (
          <ManageGroupsSheet
            meta={meta}
            onClose={() => setManageOpen(false)}
            onSaved={() => {
              setManageOpen(false)
              void client.invalidateQueries({ queryKey: MONITORING_QUERY_KEY })
            }}
          />
        )}
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
