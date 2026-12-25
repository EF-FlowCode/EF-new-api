import { createFileRoute, redirect } from '@tanstack/react-router'
import { legacySettingsRedirect } from '@/features/admin/registry'

export const Route = createFileRoute(
  '/_authenticated/system-settings/content/$section'
)({
  beforeLoad: ({ params }) => {
    throw redirect({
      ...legacySettingsRedirect('content', params.section, 'site', 'content'),
      replace: true,
    })
  },
})
