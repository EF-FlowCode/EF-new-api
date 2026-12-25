import { createFileRoute, redirect } from '@tanstack/react-router'
import { legacySettingsRedirect } from '@/features/admin/registry'

export const Route = createFileRoute(
  '/_authenticated/system-settings/auth/$section'
)({
  beforeLoad: ({ params }) => {
    throw redirect({
      ...legacySettingsRedirect('auth', params.section, 'site', 'login'),
      replace: true,
    })
  },
})
