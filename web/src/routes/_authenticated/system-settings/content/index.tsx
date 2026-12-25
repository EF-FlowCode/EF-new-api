import { createFileRoute, redirect } from '@tanstack/react-router'
import { legacySettingsRedirect } from '@/features/admin/registry'

export const Route = createFileRoute('/_authenticated/system-settings/content/')({
  beforeLoad: () => {
    throw redirect({
      ...legacySettingsRedirect('content', 'announcements', 'site', 'content'),
      replace: true,
    })
  },
})
