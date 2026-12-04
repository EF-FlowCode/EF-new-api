import { createFileRoute, redirect } from '@tanstack/react-router'
import { MaintenanceSettings } from '@/features/system-settings/maintenance'
import {
  MAINTENANCE_DEFAULT_SECTION,
  MAINTENANCE_SECTION_IDS,
} from '@/features/system-settings/maintenance/section-registry.tsx'

export const Route = createFileRoute(
  '/_authenticated/system-settings/maintenance/$section'
)({
  beforeLoad: ({ params }) => {
    // eflow: 批量返还已独立成页，旧地址（书签、历史链接）跳到新地址
    if (params.section === 'usage-refunds') {
      throw redirect({ to: '/usage-refunds', replace: true })
    }
    const validSections = MAINTENANCE_SECTION_IDS as unknown as string[]
    if (!validSections.includes(params.section)) {
      throw redirect({
        to: '/system-settings/maintenance/$section',
        params: { section: MAINTENANCE_DEFAULT_SECTION },
      })
    }
  },
  component: MaintenanceSettings,
})
