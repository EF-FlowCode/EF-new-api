import { createFileRoute, redirect } from '@tanstack/react-router'
import { legacySettingsRedirect } from '@/features/admin/registry'

export const Route = createFileRoute('/_authenticated/system-settings/maintenance/')({
  beforeLoad: () => {
    throw redirect({
      ...legacySettingsRedirect('maintenance', 'behavior', 'site', 'system'),
      replace: true,
    })
  },
})
