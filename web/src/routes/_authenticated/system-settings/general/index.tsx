import { createFileRoute, redirect } from '@tanstack/react-router'
import { legacySettingsRedirect } from '@/features/admin/registry'

export const Route = createFileRoute('/_authenticated/system-settings/general/')({
  beforeLoad: () => {
    throw redirect({
      ...legacySettingsRedirect('general', 'system-info', 'site', 'info'),
      replace: true,
    })
  },
})
