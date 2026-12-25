import { createFileRoute, redirect } from '@tanstack/react-router'
import { legacySettingsRedirect } from '@/features/admin/registry'

export const Route = createFileRoute(
  '/_authenticated/system-settings/general/$section'
)({
  beforeLoad: ({ params }) => {
    throw redirect({
      ...legacySettingsRedirect('general', params.section, 'site', 'info'),
      replace: true,
    })
  },
})
