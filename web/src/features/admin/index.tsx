import { useParams } from '@tanstack/react-router'
import { useAuthStore } from '@/stores/auth-store'
import { useStatus } from '@/hooks/use-status'
import { AdminPage } from './components/admin-page'
import { findAdminObject, visibleTabs } from './registry'

/** /admin/$object/$tab 的页面：骨架 + 当前标签组件 */
export function AdminObjectPage() {
  const { object: objectId, tab: tabId } = useParams({
    from: '/_authenticated/admin/$object/$tab',
  })
  const role = useAuthStore((s) => s.auth.user?.role ?? 0)
  const { status } = useStatus()
  const object = findAdminObject(objectId)
  if (!object) return null
  const tabs = visibleTabs(object, role, {
    status: (status as Record<string, unknown> | null) ?? null,
  })
  const activeTab = tabs.find((t) => t.id === tabId) ?? tabs[0]
  if (!activeTab) return null
  const Tab = activeTab.component
  return (
    <AdminPage object={object} tabs={tabs} activeTab={activeTab}>
      <Tab key={`${object.id}/${activeTab.id}`} />
    </AdminPage>
  )
}
