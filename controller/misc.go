package controller

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"eflow.local/new-api/common"
	"eflow.local/new-api/constant"
	"eflow.local/new-api/i18n"
	"eflow.local/new-api/internal/drainpool"
	"eflow.local/new-api/middleware"
	"eflow.local/new-api/model"
	"eflow.local/new-api/oauth"
	"eflow.local/new-api/service"
	"eflow.local/new-api/setting"
	"eflow.local/new-api/setting/console_setting"
	"eflow.local/new-api/setting/operation_setting"
	"eflow.local/new-api/setting/system_setting"

	"github.com/gin-gonic/gin"
)

func TestStatus(c *gin.Context) {
	err := model.PingDB()
	if err != nil {
		common.ApiErrorStatus(c, http.StatusServiceUnavailable, common.NewMessage("Database connection failed"))
		return
	}
	// 获取HTTP统计信息
	httpStats := middleware.GetStats()
	c.JSON(http.StatusOK, gin.H{
		"success":    true,
		"message":    "Server is running",
		"http_stats": httpStats,
	})
	return
}

func GetStatus(c *gin.Context) {

	authSettings := common.GetAuthSettings()
	userQuotaSettings := common.GetUserQuotaSettings()
	brandingSettings := common.GetBrandingSettings()
	featureSettings := common.GetFeatureSettings()
	autoGroupPolicy := setting.GetAutoGroupPolicy()
	midjourneySettings := setting.GetMidjourneySettings()
	cs := console_setting.GetConsoleSetting()
	groupMonitoringSetting := operation_setting.GetGroupMonitoringSetting()
	generalSetting := operation_setting.GetGeneralSetting()
	siteModeSettings := operation_setting.GetSiteModeSettings()
	epayConfig := operation_setting.GetEpayConfig()
	stripeConfig := setting.GetStripeConfig()
	legacyOAuthSettings := system_setting.GetLegacyOAuthSettings()
	discordSettings := system_setting.GetDiscordSettings()
	oidcSettings := system_setting.GetOIDCSettings()
	serverSettings := system_setting.GetServerSettings()
	attachmentSettings := setting.GetTicketAttachmentSettings()
	common.OptionMapRWMutex.RLock()
	defer common.OptionMapRWMutex.RUnlock()

	passkeySetting := system_setting.GetPasskeySettings()
	legalSetting := system_setting.GetLegalSettings()

	data := gin.H{
		"version":                     common.Version,
		"start_time":                  common.StartTime,
		"redis_enabled":               common.RedisEnabled,
		"email_verification":          authSettings.EmailVerificationEnabled,
		"github_oauth":                legacyOAuthSettings.GitHubOAuthEnabled,
		"github_client_id":            legacyOAuthSettings.GitHubClientId,
		"discord_oauth":               discordSettings.Enabled,
		"discord_client_id":           discordSettings.ClientId,
		"linuxdo_oauth":               legacyOAuthSettings.LinuxDOOAuthEnabled,
		"linuxdo_client_id":           legacyOAuthSettings.LinuxDOClientId,
		"linuxdo_minimum_trust_level": legacyOAuthSettings.LinuxDOMinimumTrustLevel,
		"telegram_oauth":              legacyOAuthSettings.TelegramOAuthEnabled,
		"telegram_bot_name":           legacyOAuthSettings.TelegramBotName,
		"telegram_oidc":               legacyOAuthSettings.TelegramOIDCEnabled(),
		"system_name":                 brandingSettings.SystemName,
		"logo":                        brandingSettings.Logo,
		"footer_html":                 brandingSettings.Footer,
		"wechat_qrcode":               legacyOAuthSettings.WeChatAccountQRCodeImageURL,
		"wechat_login":                legacyOAuthSettings.WeChatAuthEnabled,
		"server_address":              serverSettings.Address,
		"turnstile_check":             authSettings.TurnstileCheckEnabled,
		"turnstile_site_key":          authSettings.TurnstileSiteKey,
		"group_monitoring_url":        brandingSettings.GroupMonitoringURL,
		"group_monitoring_available":  len(service.MonitoredGroups(groupMonitoringSetting)) > 0,
		"affiliate_enabled":           userQuotaSettings.AffiliateEnabled,
		"docs_link":                   generalSetting.DocsLink,
		"quota_per_unit":              common.GetQuotaPerUnit(),
		// 兼容旧前端：保留 display_in_currency，同时提供新的 quota_display_type
		"display_in_currency":           generalSetting.QuotaDisplayType != operation_setting.QuotaDisplayTypeTokens,
		"quota_display_type":            generalSetting.QuotaDisplayType,
		"custom_currency_symbol":        generalSetting.CustomCurrencySymbol,
		"custom_currency_exchange_rate": generalSetting.CustomCurrencyExchangeRate,
		"enable_batch_update":           common.BatchUpdateEnabled,
		"enable_drawing":                featureSettings.DrawingEnabled,
		"enable_task":                   featureSettings.TaskEnabled,
		"enable_data_export":            featureSettings.DataExportEnabled,
		"data_export_default_time":      featureSettings.DataExportDefaultTime,
		"default_collapse_sidebar":      featureSettings.DefaultCollapseSidebar,
		"mj_notify_enabled":             midjourneySettings.NotifyEnabled,
		"chats":                         setting.GetChats(),
		"demo_site_enabled":             siteModeSettings.DemoSiteEnabled,
		"self_use_mode_enabled":         siteModeSettings.SelfUseModeEnabled,
		"register_enabled":              authSettings.RegistrationEnabled,
		"password_login_enabled":        authSettings.PasswordLoginEnabled,
		"password_register_enabled":     authSettings.PasswordRegisterEnabled,
		"default_use_auto_group":        autoGroupPolicy.DefaultUseAutoGroup,

		"usd_exchange_rate": epayConfig.USDExchangeRate,
		"price":             epayConfig.Price,
		"stripe_unit_price": stripeConfig.UnitPrice,

		// 面板启用开关
		"api_info_enabled":      cs.ApiInfoEnabled,
		"uptime_kuma_enabled":   cs.UptimeKumaEnabled,
		"announcements_enabled": cs.AnnouncementsEnabled,
		"faq_enabled":           cs.FAQEnabled,

		// 模块管理配置
		"HeaderNavModules":    common.OptionMap["HeaderNavModules"],
		"SidebarModulesAdmin": common.OptionMap["SidebarModulesAdmin"],

		"oidc_enabled":                          oidcSettings.Enabled,
		"oidc_client_id":                        oidcSettings.ClientId,
		"oidc_authorization_endpoint":           oidcSettings.AuthorizationEndpoint,
		"oidc_display_name":                     oidcSettings.GetEffectiveDisplayName(),
		"passkey_login":                         passkeySetting.Enabled,
		"passkey_display_name":                  passkeySetting.RPDisplayName,
		"passkey_rp_id":                         passkeySetting.RPID,
		"passkey_allow_insecure":                passkeySetting.AllowInsecureOrigin,
		"passkey_user_verification":             passkeySetting.UserVerification,
		"passkey_attachment":                    passkeySetting.AttachmentPreference,
		"setup":                                 constant.IsSetupComplete(),
		"user_agreement_enabled":                legalSetting.UserAgreement != "",
		"privacy_policy_enabled":                legalSetting.PrivacyPolicy != "",
		"checkin_enabled":                       operation_setting.GetCheckinSetting().Enabled,
		"invitation_code_enabled":               authSettings.InvitationCodeEnabled,
		"invitation_code_oauth_required":        authSettings.InvitationCodeOAuthRequired,
		"invitation_code_user_generate_enabled": authSettings.InvitationCodeUserGenerateEnabled,

		// 工单附件配置下发给前端，避免选文件后才发现不支持。
		"ticket_attachment_enabled":      attachmentSettings.Enabled,
		"ticket_attachment_max_size":     attachmentSettings.MaxSize,
		"ticket_attachment_max_count":    attachmentSettings.MaxCount,
		"ticket_attachment_allowed_exts": attachmentSettings.AllowedExts,
	}

	// 根据启用状态注入可选内容
	if cs.ApiInfoEnabled {
		data["api_info"] = console_setting.GetApiInfo()
	}
	if cs.AnnouncementsEnabled {
		data["announcements"] = console_setting.GetAnnouncements()
	}
	if cs.FAQEnabled {
		data["faq"] = console_setting.GetFAQ()
	}

	// Add enabled custom OAuth providers
	customProviders := oauth.GetEnabledCustomProviders()
	if len(customProviders) > 0 {
		type CustomOAuthInfo struct {
			Id                    int    `json:"id"`
			Name                  string `json:"name"`
			Slug                  string `json:"slug"`
			Icon                  string `json:"icon"`
			ClientId              string `json:"client_id"`
			AuthorizationEndpoint string `json:"authorization_endpoint"`
			Scopes                string `json:"scopes"`
		}
		providersInfo := make([]CustomOAuthInfo, 0, len(customProviders))
		for _, p := range customProviders {
			config := p.GetConfig()
			providersInfo = append(providersInfo, CustomOAuthInfo{
				Id:                    config.Id,
				Name:                  config.Name,
				Slug:                  config.Slug,
				Icon:                  config.Icon,
				ClientId:              config.ClientId,
				AuthorizationEndpoint: config.AuthorizationEndpoint,
				Scopes:                config.Scopes,
			})
		}
		data["custom_oauth_providers"] = providersInfo
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    data,
	})
	return
}

func GetNotice(c *gin.Context) {
	common.OptionMapRWMutex.RLock()
	notice := common.OptionMap["Notice"]
	common.OptionMapRWMutex.RUnlock()
	serveRevalidatedJSON(c, notice)
}

func GetAbout(c *gin.Context) {
	common.OptionMapRWMutex.RLock()
	about := common.OptionMap["About"]
	common.OptionMapRWMutex.RUnlock()
	serveRevalidatedJSON(c, about)
}

func GetUserAgreement(c *gin.Context) {
	serveRevalidatedJSON(c, system_setting.GetLegalSettings().UserAgreement)
}

func GetPrivacyPolicy(c *gin.Context) {
	serveRevalidatedJSON(c, system_setting.GetLegalSettings().PrivacyPolicy)
}

func GetMidjourney(c *gin.Context) {
	common.OptionMapRWMutex.RLock()
	defer common.OptionMapRWMutex.RUnlock()
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    common.OptionMap["Midjourney"],
	})
	return
}

func GetHomePageContent(c *gin.Context) {
	common.OptionMapRWMutex.RLock()
	homePageContent := common.OptionMap["HomePageContent"]
	common.OptionMapRWMutex.RUnlock()
	serveRevalidatedJSON(c, homePageContent)
}

// Bound account lookup and SMTP work together. No Gin context survives the request.
var accountEmailSlots = make(chan struct{}, 32)
var sendRegistrationMail = common.SendEmail

func dispatchAccountEmail(c *gin.Context, deliver func()) {
	select {
	case accountEmailSlots <- struct{}{}:
		if !common.VerificationStoreReady() {
			<-accountEmailSlots
			verificationStoreError(c)
			return
		}
		drainpool.Go(func() {
			defer func() {
				<-accountEmailSlots
				if recover() != nil {
					common.SysError("account email worker failed")
				}
			}()
			deliver()
		})
	default:
		c.AbortWithStatus(http.StatusTooManyRequests)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": ""})
}

func SendEmailVerification(c *gin.Context) {
	authSettings := common.GetRequestAuthSettings(c)
	brandingSettings := common.GetBrandingSettings()
	email := model.NormalizeEmail(c.Query("email"))
	if err := common.Validate.Var(email, "required,email"); err != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	parts := strings.Split(email, "@")
	if len(parts) != 2 {
		common.ApiErrorT(c, "Invalid email address")
		return
	}
	localPart := parts[0]
	domainPart := parts[1]
	if authSettings.EmailDomainRestrictionEnabled {
		allowed := slices.Contains(authSettings.EmailDomainWhitelist, domainPart)
		if !allowed {
			common.ApiErrorT(c, "The administrator has enabled the email domain name whitelist, and your email address is not allowed due to special symbols or it's not in the whitelist.")
			return
		}
	}
	if authSettings.EmailAliasRestrictionEnabled {
		containsSpecialSymbols := strings.Contains(localPart, "+") || strings.Contains(localPart, ".")
		if containsSpecialSymbols {
			common.ApiErrorT(c, "The administrator has restricted email address aliases, and your email address was rejected because it contains special symbols.")
			return
		}
	}

	if userID := c.GetInt("id"); userID > 0 {
		// The authenticated binding flow retains its own verification purpose.
		if model.IsEmailAlreadyTaken(email) {
			common.ApiErrorT(c, "Email address is already in use")
			return
		}
		purpose := common.EmailBindVerificationPurpose(userID)
		code, err := common.GetOrCreateVerificationCodeWithKey(email, purpose, 6)
		if err != nil {
			verificationStoreError(c)
			return
		}
		subject, content := verificationEmail(i18n.StatedLang(c), brandingSettings.SystemName, code)
		if err := common.SendEmail(subject, email, content); err != nil {
			common.ApiError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"success": true, "message": ""})
		return
	}
	if !authSettings.RegistrationEnabled || !authSettings.PasswordRegisterEnabled || !authSettings.EmailVerificationEnabled {
		common.ApiErrorT(c, "New user registration has been disabled by administrator")
		return
	}
	lang := i18n.StatedLang(c)
	dispatchAccountEmail(c, func() {
		count, err := model.CountUsersByEmail(email)
		if err != nil {
			common.SysError("registration email lookup failed")
			return
		}
		settings := common.GetAuthSettings()
		if count != 0 || !settings.RegistrationEnabled || !settings.PasswordRegisterEnabled || !settings.EmailVerificationEnabled {
			return
		}
		if err := common.DeliverRegistrationCode(email, func(code string) error {
			subject, content := verificationEmail(lang, brandingSettings.SystemName, code)
			return sendRegistrationMail(subject, email, content)
		}); err != nil {
			common.SysError("registration email delivery failed")
		}
	})
}

func verificationEmail(lang, name, code string) (string, string) {
	systemName := map[string]any{"SystemName": name}
	subject := i18n.Translate(lang, i18n.MsgEmailVerificationSubject, systemName)
	content := fmt.Sprintf("<p>%s</p><p>%s</p><p>%s</p>",
		i18n.Translate(lang, i18n.MsgEmailVerificationGreeting, systemName),
		i18n.Translate(lang, i18n.MsgEmailVerificationCode, map[string]any{"Code": code}),
		i18n.Translate(lang, i18n.MsgEmailVerificationValidity, map[string]any{"Minutes": common.VerificationValidMinutes}))
	return subject, content
}

// Compare and consume only the undelivered value. Never erase a later request's code.
func deliverAccountCode(key, recipient, purpose, code, subject, content string, send func(string, string, string) error) {
	if err := common.RegisterVerificationCodeWithKey(key, code, purpose); err != nil {
		common.SysError("account verification store unavailable")
		return
	}
	delivered := false
	defer func() {
		if !delivered {
			if _, err := common.ConsumeVerificationCodeWithKey(key, code, purpose); err != nil {
				common.SysError("failed to revoke undelivered account email code")
			}
		}
	}()
	if err := send(subject, recipient, content); err != nil {
		common.SysError("account email delivery failed")
		return
	}
	delivered = true
}

var sendPasswordResetMail = common.SendEmail

func SendPasswordResetEmail(c *gin.Context) {
	if !common.GetRequestAuthSettings(c).PasswordLoginEnabled {
		common.ApiErrorT(c, "Password login has been disabled by administrator")
		return
	}
	email := model.NormalizeEmail(c.Query("email"))
	if err := common.Validate.Var(email, "required,email"); err != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	dispatchAccountEmail(c, func() {
		user, err := model.GetUniqueUserByEmail(email)
		if err != nil {
			if !errors.Is(err, model.ErrEmailNotFound) {
				common.SysError("password reset email lookup failed")
			}
			return
		}
		// Keep the strict comparison and deliver to the spelling stored in the DB.
		if model.NormalizeEmail(user.Email) != email || !common.GetAuthSettings().PasswordLoginEnabled {
			return
		}
		code := common.GenerateVerificationCode(0)
		link := fmt.Sprintf("%s/user/reset?email=%s&token=%s", system_setting.GetServerAddress(), url.QueryEscape(email), url.QueryEscape(code))
		subject, content := service.RenderPasswordResetEmail(common.GetBrandingSettings().SystemName, link, common.VerificationValidMinutes)
		deliverAccountCode(email, strings.TrimSpace(user.Email), common.PasswordResetPurpose, code, subject, content, sendPasswordResetMail)
	})
}

type PasswordResetRequest struct {
	Email string `json:"email"`
	Token string `json:"token"`
}

func ResetPassword(c *gin.Context) {
	var req PasswordResetRequest
	err := common.DecodeJson(c.Request.Body, &req)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	req.Email = model.NormalizeEmail(req.Email)
	if req.Email == "" || req.Token == "" {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	valid, err := common.ConsumeVerificationCodeWithKey(req.Email, req.Token, common.PasswordResetPurpose)
	if err != nil {
		verificationStoreError(c)
		return
	}
	if !valid {
		common.ApiErrorT(c, "Password reset link is invalid or has expired")
		return
	}
	password := common.GenerateVerificationCode(12)
	err = model.ResetUserPasswordByEmail(req.Email, password)
	if err != nil {
		if errors.Is(err, model.ErrEmailNotFound) || errors.Is(err, model.ErrEmailAmbiguous) {
			common.ApiErrorT(c, "Password reset link is invalid or has expired")
			return
		}
		common.ApiError(c, err)
		return
	}
	// eflow: 重置密码通常意味着怀疑账号失守，作废该用户全部登录会话并刷新用户缓存。
	if user, err := model.GetUniqueUserByEmail(req.Email); err == nil {
		revokeUserSessions(c, user.Id, false)
		if err := model.InvalidateUserCache(user.Id); err != nil {
			common.SysLog(fmt.Sprintf("failed to invalidate user cache for user %d: %s", user.Id, err.Error()))
		}
		sendSecurityNotice(c, user, user.Email, securityEvent{key: i18n.MsgEmailSecurityPasswordReset})
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    password,
	})
	return
}

func verificationStoreError(c *gin.Context) {
	c.JSON(http.StatusServiceUnavailable, gin.H{"success": false, "message": common.ErrVerificationStoreUnavailable.Error()})
}
