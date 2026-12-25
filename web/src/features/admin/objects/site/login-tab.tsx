// eflow: 注册与登录设置 — /admin/site/login（basic-auth / oauth / custom-oauth / passkey / bot-protection）
import { useAdminSection, AdminSectionSwitcher } from '../../components/admin-section-switcher'
import { WithSystemOptions } from '../../components/with-system-options'
import { getAuthSectionContent } from '@/features/system-settings/auth/section-registry.tsx'
import type { AuthSettings } from '@/features/system-settings/types'
import { SITE_LOGIN_SECTIONS } from './section-refs'

const defaults = {
  PasswordLoginEnabled: true,
  PasswordRegisterEnabled: true,
  EmailVerificationEnabled: false,
  RegisterEnabled: true,
  EmailDomainRestrictionEnabled: false,
  EmailAliasRestrictionEnabled: false,
  EmailDomainWhitelist: '',
  InvitationCodeEnabled: false,
  InvitationCodeOAuthRequired: false,
  InvitationCodeUserGenerateEnabled: false,
  InvitationCodePolicy: '',
  GitHubOAuthEnabled: false,
  GitHubClientId: '',
  GitHubClientSecret: '',
  'discord.enabled': false,
  'discord.client_id': '',
  'discord.client_secret': '',
  'oidc.enabled': false,
  'oidc.display_name': '',
  'oidc.client_id': '',
  'oidc.client_secret': '',
  'oidc.well_known': '',
  'oidc.authorization_endpoint': '',
  'oidc.token_endpoint': '',
  'oidc.user_info_endpoint': '',
  TelegramOAuthEnabled: false,
  TelegramBotToken: '',
  TelegramBotName: '',
  TelegramClientId: '',
  TelegramClientSecret: '',
  LinuxDOOAuthEnabled: false,
  LinuxDOClientId: '',
  LinuxDOClientSecret: '',
  LinuxDOMinimumTrustLevel: '0',
  WeChatAuthEnabled: false,
  WeChatServerAddress: '',
  WeChatServerToken: '',
  WeChatAccountQRCodeImageURL: '',
  TurnstileCheckEnabled: false,
  TurnstileSiteKey: '',
  TurnstileSecretKey: '',
  'passkey.enabled': false,
  'passkey.rp_display_name': '',
  'passkey.rp_id': '',
  'passkey.origins': '',
  'passkey.allow_insecure_origin': false,
  'passkey.user_verification': 'preferred',
  'passkey.attachment_preference': '',
} as unknown as AuthSettings

export default function SiteLoginTab() {
  const active = useAdminSection(SITE_LOGIN_SECTIONS)
  return (
    <div>
      <AdminSectionSwitcher sections={SITE_LOGIN_SECTIONS} active={active} />
      <WithSystemOptions defaults={defaults}>
        {(settings) =>
          getAuthSectionContent(
            active as Parameters<typeof getAuthSectionContent>[0],
            settings
          )
        }
      </WithSystemOptions>
    </div>
  )
}
