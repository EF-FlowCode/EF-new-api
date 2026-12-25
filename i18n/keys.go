package i18n

// Message keys of i18n/locales/*.yaml, for text the backend translates itself:
// errors returned to AI clients and scripts, emails and notifications. Web
// console messages are not listed here; the web console translates them (see
// common.Message). eflow keeps en and zh-CN only.

// Errors returned to AI clients and token-authenticated scripts
const (
	MsgDatabaseError          = "common.database_error"
	MsgAuthUserBanned         = "auth.user_banned"
	MsgTokenInvalid           = "token.invalid"
	MsgTokenNotProvided       = "token.not_provided"
	MsgTokenStatusUnavailable = "token.status_unavailable"

	MsgAuthClientIPUnresolved     = "auth.client_ip_unresolved"
	MsgAuthTokenIPNotAllowed      = "auth.token_ip_not_allowed"
	MsgAuthTokenGroupForbidden    = "auth.token_group_forbidden"
	MsgAuthTokenGroupDeprecated   = "auth.token_group_deprecated"
	MsgAuthChannelSelectForbidden = "auth.channel_select_forbidden"
	// eflow: 令牌未选分组、用户主分组又未被授权
	MsgAuthUserGroupUnauthorized = "auth.user_group_unauthorized"

	MsgRateLimitReached      = "rate_limit.reached"
	MsgRateLimitTotalReached = "rate_limit.total_reached"
	// eflow: 按用户 × 模型的每分钟请求数限制
	MsgRateLimitModelRPM = "rate_limit.model_rpm"

	MsgDistributorInvalidRequest   = "distributor.invalid_request"
	MsgDistributorInvalidChannelId = "distributor.invalid_channel_id"
	MsgDistributorChannelDisabled  = "distributor.channel_disabled"
	// eflow: 渠道亲和命中的渠道已禁用
	MsgDistributorAffinityChannelDisabled = "distributor.affinity_channel_disabled"
	MsgDistributorTokenNoModelAccess      = "distributor.token_no_model_access"
	MsgDistributorTokenModelForbidden     = "distributor.token_model_forbidden"
	MsgDistributorModelNameRequired       = "distributor.model_name_required"
	MsgDistributorInvalidPlayground       = "distributor.invalid_playground_request"
	MsgDistributorGroupAccessDenied       = "distributor.group_access_denied"
	MsgDistributorGetChannelFailed        = "distributor.get_channel_failed"
	// eflow: 当前请求可用的分组都没有配置该模型
	MsgDistributorModelNotFound      = "distributor.model_not_found"
	MsgDistributorNoAvailableChannel = "distributor.no_available_channel"
	MsgDistributorInvalidParseModel  = "distributor.invalid_request_parse_model"
	// eflow: 指定渠道不支持当前请求路径
	MsgDistributorChannelPathUnsupported = "distributor.channel_path_unsupported"

	MsgQuotaUserInsufficient       = "quota.user_insufficient"
	MsgQuotaPreConsumeInsufficient = "quota.pre_consume_insufficient"
	// eflow: 结算前追加预扣时用户额度不足
	MsgQuotaReserveInsufficient          = "quota.reserve_insufficient"
	MsgRelayModelPriceNotConfigured      = "relay.model_price_not_configured"
	MsgRelayModelPriceNotConfiguredAdmin = "relay.model_price_not_configured_admin"
	MsgRelayTaskChannelDisabled          = "relay.task_channel_disabled"
	MsgRelayGroupSaturated               = "relay.group_saturated"
	MsgRelayGroupUpstreamSaturated       = "relay.group_upstream_saturated"
	MsgRelayRetryGetChannelFailed        = "relay.retry_get_channel_failed"
	MsgRelayRetryNoAvailableChannel      = "relay.retry_no_available_channel"
	MsgRelayAccessTokenUnsupported       = "relay.access_token_unsupported"
	// eflow: 渠道级限流命中
	MsgRelayChannelRateLimited = "relay.channel_rate_limited"
	// eflow: 插件任务提交被上游明确拒绝（未受理），已失败并退还预扣
	MsgRelayTaskSubmissionRejected = "relay.task_submission_rejected"
	// eflow: 插件任务提交结果待核对；请求没带 Idempotency-Key 时不提 Key
	MsgRelayTaskSubmissionPending        = "relay.task_submission_pending"
	MsgRelayTaskSubmissionPendingWithKey = "relay.task_submission_pending_with_key"
)

// Emails and the name of the token created at registration, in the
// recipient's language
const (
	MsgUserDefaultTokenName = "user.default_token_name"

	MsgEmailVerificationSubject  = "email.verification.subject"
	MsgEmailVerificationGreeting = "email.verification.greeting"
	MsgEmailVerificationCode     = "email.verification.code"
	MsgEmailVerificationValidity = "email.verification.validity"

	// eflow: 换绑邮箱时发到旧邮箱的确认码，以及换绑完成后的提醒
	MsgEmailBindConfirmSubject  = "email.bind_confirm.subject"
	MsgEmailBindConfirmGreeting = "email.bind_confirm.greeting"
	MsgEmailBindConfirmCode     = "email.bind_confirm.code"
	MsgEmailBindConfirmValidity = "email.bind_confirm.validity"
	MsgEmailChangedSubject      = "email.changed.subject"
	MsgEmailChangedGreeting     = "email.changed.greeting"
	MsgEmailChangedWarning      = "email.changed.warning"
	// eflow: 账号安全变更提醒（改密、登录方式、Passkey、两步验证）
	MsgEmailSecuritySubject           = "email.security.subject"
	MsgEmailSecurityGreeting          = "email.security.greeting"
	MsgEmailSecurityAdminGreeting     = "email.security.admin_greeting"
	MsgEmailSecurityWarning           = "email.security.warning"
	MsgEmailSecurityAdminWarning      = "email.security.admin_warning"
	MsgEmailSecurityPasswordChanged   = "email.security.password_changed"
	MsgEmailSecurityPasswordReset     = "email.security.password_reset"
	MsgEmailSecurityEmailChanged      = "email.security.email_changed"
	MsgEmailSecurityEmailRemoved      = "email.security.email_removed"
	MsgEmailSecurityLoginLinked       = "email.security.login_linked"
	MsgEmailSecurityLoginUnlinked     = "email.security.login_unlinked"
	MsgEmailSecurityWeChat            = "email.security.wechat"
	MsgEmailSecurityPasskeyAdded      = "email.security.passkey_added"
	MsgEmailSecurityPasskeyRemoved    = "email.security.passkey_removed"
	MsgEmailSecurityTwoFactorEnabled  = "email.security.two_factor_enabled"
	MsgEmailSecurityTwoFactorDisabled = "email.security.two_factor_disabled"
	// eflow: 后台 SMTP 测试邮件
	MsgEmailSMTPTestSubject  = "email.smtp_test.subject"
	MsgEmailSMTPTestGreeting = "email.smtp_test.greeting"
	MsgEmailSMTPTestWorking  = "email.smtp_test.working"
	// eflow: 使用日志离线导出：邮件里给下载链接（不再带附件）
	MsgEmailLogExportSubject       = "email.log_export.subject"
	MsgEmailLogExportReady         = "email.log_export.ready"
	MsgEmailLogExportDownload      = "email.log_export.download"
	MsgEmailLogExportContents      = "email.log_export.contents"
	MsgEmailLogExportTruncated     = "email.log_export.truncated"
	MsgEmailLogExportRangeAll      = "email.log_export.range_all"
	MsgEmailLogExportFailedSubject = "email.log_export.failed_subject"
	MsgEmailLogExportFailedPack    = "email.log_export.failed_pack"
	MsgEmailLogExportFailedQuery   = "email.log_export.failed_query"
)

// Low-quota notices, in the recipient's saved language
const (
	MsgNotifyQuotaLowTitle  = "notify.quota_low_title"
	MsgNotifyQuotaLowBark   = "notify.quota_low_bark"
	MsgNotifyQuotaLowGotify = "notify.quota_low_gotify"
	MsgNotifyQuotaLowEmail  = "notify.quota_low_email"
	// eflow: API 密钥额度预警
	MsgNotifyTokenQuotaLowTitle   = "notify.token_quota_low_title"
	MsgNotifyTokenQuotaLowShort   = "notify.token_quota_low_short"
	MsgNotifyTokenQuotaLowWebhook = "notify.token_quota_low_webhook"
)

// Channel notices sent to the root user and model update watchers
const (
	MsgChannelNotifyDisabledSubject = "channel.notify_disabled_subject"
	MsgChannelNotifyDisabledContent = "channel.notify_disabled_content"
	MsgChannelNotifyEnabledSubject  = "channel.notify_enabled_subject"
	MsgChannelNotifyEnabledContent  = "channel.notify_enabled_content"
	MsgChannelTestCompletedSubject  = "channel.test_completed_subject"
	MsgChannelTestCompletedContent  = "channel.test_completed_content"
	MsgChannelResponseTimeExceeded  = "channel.response_time_exceeded"

	MsgChannelUpstreamUpdateNotifySubject   = "channel.upstream_update_notify_subject"
	MsgChannelUpstreamUpdateSummary         = "channel.upstream_update_summary"
	MsgChannelUpstreamUpdateChangedChannels = "channel.upstream_update_changed_channels"
	MsgChannelUpstreamUpdateMoreChannels    = "channel.upstream_update_more_channels"
	MsgChannelUpstreamUpdateAddedModels     = "channel.upstream_update_added_models"
	MsgChannelUpstreamUpdateRemovedModels   = "channel.upstream_update_removed_models"
	MsgChannelUpstreamUpdateFailedChannels  = "channel.upstream_update_failed_channels"
	MsgChannelUpstreamUpdateMoreOmitted     = "channel.upstream_update_more_omitted"
)
