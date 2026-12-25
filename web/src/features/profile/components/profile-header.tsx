import { useTranslation } from 'react-i18next'
import { getRoleLabel } from '@/lib/roles'
import { Avatar, AvatarFallback } from '@/components/ui/avatar'
import { StatusBadge } from '@/components/status-badge'
import { getDisplayName, getUserInitials } from '../lib'
import type { UserProfile } from '../types'

/** 账号身份信息。余额、消耗、请求数只在钱包和总览显示，这里不重复。 */
export function ProfileHeader({ profile }: { profile: UserProfile }) {
  const { t } = useTranslation()
  const fields = [
    { key: 'username', label: t('Username'), value: profile.username },
    { key: 'id', label: t('User ID'), value: String(profile.id) },
    { key: 'email', label: t('Email'), value: profile.email },
    { key: 'group', label: t('Group'), value: profile.group },
  ].filter((field) => field.value)

  return (
    <section className='rounded-lg border p-4 sm:p-5'>
      <div className='flex items-center gap-3 sm:gap-4'>
        <Avatar className='size-12 rounded-lg sm:size-14'>
          <AvatarFallback className='bg-primary/10 text-primary rounded-lg text-base font-medium'>
            {getUserInitials(profile)}
          </AvatarFallback>
        </Avatar>
        <div className='flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1'>
          <h2 className='min-w-0 text-lg font-semibold wrap-anywhere'>
            {getDisplayName(profile)}
          </h2>
          <StatusBadge
            label={getRoleLabel(profile.role)}
            variant='neutral'
            copyable={false}
          />
        </div>
      </div>
      <dl className='mt-4 flex flex-wrap gap-x-8 gap-y-3 border-t pt-4 text-sm'>
        {fields.map((field) => (
          <div key={field.key} className='min-w-0'>
            <dt className='text-muted-foreground text-xs'>{field.label}</dt>
            <dd className='mt-0.5 wrap-anywhere'>{field.value}</dd>
          </div>
        ))}
      </dl>
    </section>
  )
}
