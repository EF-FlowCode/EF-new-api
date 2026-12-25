import { createFileRoute, redirect } from '@tanstack/react-router'
import { legacySettingsRedirect } from '@/features/admin/registry'

export const Route = createFileRoute('/_authenticated/system-settings/integrations/')({
  beforeLoad: () => {
    throw redirect({
      ...legacySettingsRedirect('integrations', 'payment', 'finance', 'payment'),
      replace: true,
    })
  },
})
