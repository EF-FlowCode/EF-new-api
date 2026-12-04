import { createFileRoute, redirect } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'
import { useAuthStore } from '@/stores/auth-store'
import { ROLE } from '@/lib/roles'
import { SectionPageLayout } from '@/components/layout'
import { UsageRefunds } from '@/features/usage-refunds'

// eflow: 批量返还余额直接动用户余额，后端接口是 RootAuth。独立成页前它是系统设置的一个
// 分区，受 system-settings 路由守卫限制；这里保持同样的门槛：只放行超级管理员。
export const Route = createFileRoute('/_authenticated/usage-refunds/')({
  beforeLoad: () => {
    const { auth } = useAuthStore.getState()

    if (auth.user?.role !== ROLE.SUPER_ADMIN) {
      throw redirect({
        to: '/403',
      })
    }
  },
  component: UsageRefundsPage,
})

function UsageRefundsPage() {
  const { t } = useTranslation()
  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>{t('Usage refunds')}</SectionPageLayout.Title>
      <SectionPageLayout.Description>
        {t(
          'Return balance to users in bulk: set conditions, preview, confirm, then execute.'
        )}
      </SectionPageLayout.Description>
      <SectionPageLayout.Content>
        <UsageRefunds />
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
