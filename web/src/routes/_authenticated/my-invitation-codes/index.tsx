import z from 'zod'
import { useQueryClient } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'
import { STATUS_QUERY_KEY } from '@/lib/status-query'
import { useIsStaff } from '@/hooks/use-admin'
import { useStatus } from '@/hooks/use-status'
import { Skeleton } from '@/components/ui/skeleton'
import { ErrorState } from '@/components/error-state'
import { FeatureUnavailable } from '@/components/feature-unavailable'
import { AppHeader, Main, SectionPageLayout } from '@/components/layout'
import { MyInvitationCodes } from '@/features/invitation-codes/my-codes'

const myInvitationCodesSearchSchema = z.object({
  page: z.number().int().positive().optional().catch(1),
  pageSize: z.number().int().positive().optional().catch(20),
  status: z
    .enum(['active', 'disabled', 'expired', 'exhausted'])
    .optional()
    .catch(undefined),
})

export const Route = createFileRoute('/_authenticated/my-invitation-codes/')({
  validateSearch: myInvitationCodesSearchSchema,
  component: MyInvitationCodesPage,
})

function MyInvitationCodesPage() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const { status, loading, error } = useStatus()
  const isStaff = useIsStaff()

  // 客服及以上不受全局开关限制，不用等站点状态
  if (isStaff || status?.invitation_code_user_generate_enabled === true) {
    return <MyInvitationCodes />
  }

  // 站点状态没读到时不能当成「已关闭」
  if (!status && (loading || error)) {
    return (
      <SectionPageLayout>
        <SectionPageLayout.Title>
          {t('My invitation codes')}
        </SectionPageLayout.Title>
        <SectionPageLayout.Content>
          {error ? (
            <div className='rounded-lg border'>
              <ErrorState
                title={t('Failed to load')}
                onRetry={() =>
                  void queryClient.refetchQueries({
                    queryKey: STATUS_QUERY_KEY,
                  })
                }
              />
            </div>
          ) : (
            <Skeleton className='h-48 w-full' />
          )}
        </SectionPageLayout.Content>
      </SectionPageLayout>
    )
  }

  return (
    <>
      <AppHeader />
      <Main className='overflow-y-auto'>
        <FeatureUnavailable
          title={t('Invitation code generation is not available')}
          description={t(
            'The administrator has disabled self-service invitation code generation.'
          )}
        />
      </Main>
    </>
  )
}
