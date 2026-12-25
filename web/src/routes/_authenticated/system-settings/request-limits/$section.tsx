import { createFileRoute, redirect } from '@tanstack/react-router'
import { legacySettingsRedirect } from '@/features/admin/registry'

export const Route = createFileRoute(
  '/_authenticated/system-settings/request-limits/$section'
)({
  beforeLoad: ({ params }) => {
    throw redirect({
      ...legacySettingsRedirect('request-limits', params.section, 'users', 'rate-limit'),
      replace: true,
    })
  },
})
