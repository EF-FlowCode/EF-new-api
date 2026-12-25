import { createFileRoute, redirect } from '@tanstack/react-router'
import { legacySettingsRedirect } from '@/features/admin/registry'

export const Route = createFileRoute('/_authenticated/system-settings/auth/')({
  beforeLoad: () => {
    throw redirect({
      ...legacySettingsRedirect('auth', 'basic-auth', 'site', 'login'),
      replace: true,
    })
  },
})
