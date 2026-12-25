import { createFileRoute, redirect } from '@tanstack/react-router'
import { legacySettingsRedirect } from '@/features/admin/registry'

export const Route = createFileRoute('/_authenticated/system-settings/models/')({
  beforeLoad: () => {
    throw redirect({
      ...legacySettingsRedirect('models', 'ratio', 'models', 'pricing'),
      replace: true,
    })
  },
})
