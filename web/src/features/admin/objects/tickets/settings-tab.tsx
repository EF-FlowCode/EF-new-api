// eflow: 工单分配与通知设置 — /admin/tickets/settings
import { WithSystemOptions } from '../../components/with-system-options'
import { getIntegrationsSectionContent } from '@/features/system-settings/integrations/section-registry.tsx'
import type { IntegrationSettings } from '@/features/system-settings/types'

const defaults = {
  'ticket_setting.staff_ids': '',
  'ticket_setting.invoice_enabled': false,
  'ticket_setting.attachment_max_size': 10,
  'ticket_setting.attachment_types': '',
} as unknown as IntegrationSettings

export default function TicketsSettingsTab() {
  return (
    <WithSystemOptions defaults={defaults}>
      {(settings) => getIntegrationsSectionContent('ticket', settings)}
    </WithSystemOptions>
  )
}
