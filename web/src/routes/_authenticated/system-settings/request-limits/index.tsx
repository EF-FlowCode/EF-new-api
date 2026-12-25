import { createFileRoute, redirect } from '@tanstack/react-router'
import { legacySettingsRedirect } from '@/features/admin/registry'

export const Route = createFileRoute('/_authenticated/system-settings/request-limits/')({
  beforeLoad: () => {
    throw redirect({
      ...legacySettingsRedirect('request-limits', 'rate-limit', 'users', 'rate-limit'),
      replace: true,
    })
  },
})
