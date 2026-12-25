// eflow: 渠道列表标签 — /admin/channels/list
import { ChannelsDialogs } from '@/features/channels/components/channels-dialogs'
import { ChannelsPrimaryButtons } from '@/features/channels/components/channels-primary-buttons'
import { ChannelsProvider } from '@/features/channels/components/channels-provider'
import { ChannelsTable } from '@/features/channels/components/channels-table'
import { AdminPageActions } from '../../components/admin-actions'

export default function ChannelsListTab() {
  return (
    <ChannelsProvider>
      <AdminPageActions>
        <ChannelsPrimaryButtons />
      </AdminPageActions>
      <ChannelsTable />
      <ChannelsDialogs />
    </ChannelsProvider>
  )
}
