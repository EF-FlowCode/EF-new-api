import { createFileRoute, redirect } from '@tanstack/react-router'
import { legacySettingsRedirect } from '@/features/admin/registry'

export const Route = createFileRoute(
  '/_authenticated/system-settings/models/$section'
)({
  beforeLoad: ({ params }) => {
    throw redirect({
      ...legacySettingsRedirect('models', params.section, 'models', 'pricing'),
      replace: true,
    })
  },
})
