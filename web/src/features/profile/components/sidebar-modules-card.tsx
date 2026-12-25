import { useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { RotateCcw } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { useAuthStore } from '@/stores/auth-store'
import { api, CALLER_HANDLED_REQUEST_CONFIG } from '@/lib/api'
import { STATUS_QUERY_KEY } from '@/lib/status-query'
import {
  isSidebarModuleAllowedByAdmin,
  parseSidebarConfig,
} from '@/hooks/use-sidebar-config'
import { useStatus } from '@/hooks/use-status'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { InlineError } from '@/components/inline-error'
import {
  applySidebarSwitch,
  isSidebarSwitchOn,
  parseUserSidebarModules,
  type SidebarModulesConfig,
} from '../lib/sidebar-modules'
import type { UserProfile } from '../types'
import { SaveBar } from './save-bar'
import { SettingsSection } from './settings-section'
import { SwitchRow } from './switch-row'

type SectionDef = {
  key: string
  title: string
  description: string
  modules: { key: string; title: string; description: string }[]
}

type SidebarModulesCardProps = {
  profile: UserProfile
  onSaved: (sidebarModules: string) => void
}

export function SidebarModulesCard({
  profile,
  onSaved,
}: SidebarModulesCardProps) {
  const { t } = useTranslation()
  const { status, loading } = useStatus()
  const queryClient = useQueryClient()
  const [saving, setSaving] = useState(false)
  // null 表示没有改动，显示已保存的设置
  const [draft, setDraft] = useState<SidebarModulesConfig | null>(null)
  const saved = parseUserSidebarModules(profile.sidebar_modules)
  const config = draft ?? saved

  const sectionDefs: SectionDef[] = [
    {
      key: 'chat',
      title: t('Chat Area'),
      description: t('Playground and chat functions'),
      modules: [
        {
          key: 'playground',
          title: t('Playground'),
          description: t('AI model testing environment'),
        },
        {
          key: 'chat',
          title: t('Chat'),
          description: t('Chat session management'),
        },
      ],
    },
    {
      key: 'console',
      title: t('Console Area'),
      description: t('Data management and log viewing'),
      modules: [
        {
          key: 'detail',
          title: t('Dashboard'),
          description: t('System data statistics'),
        },
        {
          key: 'token',
          title: t('Token Management'),
          description: t('API token management'),
        },
        {
          key: 'log',
          title: t('Usage Logs'),
          description: t('API usage records'),
        },
        {
          key: 'midjourney',
          title: t('Drawing Logs'),
          description: t('Drawing task records'),
        },
        {
          key: 'task',
          title: t('Task Logs'),
          description: t('System task records'),
        },
      ],
    },
    {
      key: 'personal',
      title: t('Personal Center Area'),
      description: t('User personal functions'),
      modules: [
        {
          key: 'topup',
          title: t('Wallet Management'),
          description: t('Balance and top-up management'),
        },
        {
          key: 'personal',
          title: t('Personal Settings'),
          description: t('Personal info settings'),
        },
      ],
    },
  ]

  if (!status) {
    return loading ? (
      <Skeleton className='h-64 w-full' />
    ) : (
      <div className='rounded-lg border p-4 sm:p-5'>
        <InlineError
          onRetry={() =>
            void queryClient.invalidateQueries({ queryKey: STATUS_QUERY_KEY })
          }
        />
      </div>
    )
  }

  // eflow: 按上游 37d23dcc8，管理员在系统设置里关掉的区域/模块不再出现在个人侧栏开关里；
  // 状态未加载前不渲染，免得先闪出全部开关。
  const adminConfig = parseSidebarConfig(
    status.SidebarModulesAdmin as string | null | undefined
  )
  const sections = sectionDefs.flatMap((section) => {
    const modules = section.modules.filter((module) =>
      isSidebarModuleAllowedByAdmin(adminConfig, section.key, module.key)
    )
    return modules.length ? [{ ...section, modules }] : []
  })

  if (sections.length === 0) {
    return (
      <p className='text-muted-foreground rounded-lg border p-6 text-center text-sm'>
        {t('The administrator has not left any sidebar items to adjust.')}
      </p>
    )
  }

  const switches = sections.flatMap((section) => [
    { section: section.key, module: 'enabled' },
    ...section.modules.map((module) => ({
      section: section.key,
      module: module.key,
    })),
  ])
  const dirty = switches.some(
    ({ section, module }) =>
      isSidebarSwitchOn(config, section, module) !==
      isSidebarSwitchOn(saved, section, module)
  )
  const allOn = switches.every(({ section, module }) =>
    isSidebarSwitchOn(config, section, module)
  )

  const toggle = (section: string, module: string, value: boolean) =>
    setDraft((current) =>
      applySidebarSwitch(current ?? saved, section, module, value)
    )

  const save = async () => {
    setSaving(true)
    try {
      const serialized = JSON.stringify(config)
      const res = await api.put(
        '/api/user/self',
        { sidebar_modules: serialized },
        CALLER_HANDLED_REQUEST_CONFIG
      )
      if (!res.data.success) {
        toast.error(res.data.message || t('Save failed'))
        return
      }
      // Sync to auth-store so useSidebarConfig re-runs and the sidebar
      // updates immediately without needing a page refresh.
      const { user, setUser } = useAuthStore.getState().auth
      if (user) setUser({ ...user, sidebar_modules: serialized })
      onSaved(serialized)
      setDraft(null)
      toast.success(t('Saved successfully'))
    } catch {
      toast.error(t('Save failed, please retry'))
    } finally {
      setSaving(false)
    }
  }

  return (
    <>
      <div className='space-y-4'>
        <div className='flex flex-wrap items-center justify-between gap-2'>
          <p className='text-muted-foreground min-w-0 text-sm'>
            {t('Items you turn off are hidden from your sidebar only.')}
          </p>
          <Button
            variant='outline'
            size='sm'
            disabled={allOn || saving}
            onClick={() => setDraft({})}
          >
            <RotateCcw />
            {t('Reset to Default')}
          </Button>
        </div>
        <fieldset
          disabled={saving}
          className='grid min-w-0 gap-4 @3xl/content:grid-cols-2 @3xl/content:items-start @5xl/content:grid-cols-3'
        >
          {sections.map((section) => {
            const sectionOn = isSidebarSwitchOn(config, section.key, 'enabled')
            return (
              <SettingsSection
                key={section.key}
                title={section.title}
                contentClassName='divide-y py-1 sm:py-2'
              >
                <SwitchRow
                  id={`sidebar-${section.key}`}
                  title={t('Show this section')}
                  description={section.description}
                  checked={sectionOn}
                  onCheckedChange={(value) =>
                    toggle(section.key, 'enabled', value)
                  }
                />
                {section.modules.map((module) => (
                  <SwitchRow
                    key={module.key}
                    id={`sidebar-${section.key}-${module.key}`}
                    title={module.title}
                    description={module.description}
                    disabled={!sectionOn}
                    checked={isSidebarSwitchOn(config, section.key, module.key)}
                    onCheckedChange={(value) =>
                      toggle(section.key, module.key, value)
                    }
                  />
                ))}
              </SettingsSection>
            )
          })}
        </fieldset>
      </div>

      <SaveBar
        dirty={dirty}
        saving={saving}
        onSave={() => void save()}
        onDiscard={() => setDraft(null)}
      />
    </>
  )
}
