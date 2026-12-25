// eflow: 分组倍率与客户等级设置 — /admin/users/groups
import { WithSystemOptions } from '../../components/with-system-options'
import { getModelsSectionContent } from '@/features/system-settings/models/section-registry.tsx'
import type { ModelSettings } from '@/features/system-settings/types'

const defaults = {
  TopupGroupRatio: '',
  GroupRatio: '',
  UserUsableGroups: '',
  GroupGroupRatio: '',
  AutoGroups: '',
  DefaultUseAutoGroup: false,
  'group_ratio_setting.group_special_usable_group': '{}',
} as unknown as ModelSettings

export default function GroupsTab() {
  return (
    <WithSystemOptions defaults={defaults}>
      {(settings) => getModelsSectionContent('customer-tiers' as Parameters<typeof getModelsSectionContent>[0], settings)}
    </WithSystemOptions>
  )
}
