import { useTranslation } from 'react-i18next'
import { SectionPageLayout } from '@/components/layout'
import { InvitationCodesDialogs } from './components/invitation-codes-dialogs'
import { InvitationCodesPrimaryButtons } from './components/invitation-codes-primary-buttons'
import { InvitationCodesProvider } from './components/invitation-codes-provider'
import { InvitationCodesTable } from './components/invitation-codes-table'

export function InvitationCodes() {
  const { t } = useTranslation()
  return (
    <InvitationCodesProvider>
      <SectionPageLayout>
        <SectionPageLayout.Title>
          {t('Invitation codes')}
        </SectionPageLayout.Title>
        <SectionPageLayout.Description>
          {t('Manage registration invitation codes and review their usage')}
        </SectionPageLayout.Description>
        <SectionPageLayout.Actions>
          <InvitationCodesPrimaryButtons />
        </SectionPageLayout.Actions>
        <SectionPageLayout.Content>
          <InvitationCodesTable />
        </SectionPageLayout.Content>
      </SectionPageLayout>

      <InvitationCodesDialogs />
    </InvitationCodesProvider>
  )
}
